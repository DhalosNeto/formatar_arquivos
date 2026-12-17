package webservices_test

import (
	"bytes"
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/domain/conferencia"
	"github.com/daniel-halos/formatador/internal/domain/documento/entity"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

const prazoDeEspera = 5 * time.Second

func TestLimiteSimultaneoRejeitaArgumentosInvalidos(t *testing.T) {
	t.Parallel()
	for _, maximo := range []int{0, -1} {
		_, err := webservices.NovoLimiteSimultaneo(maximo)
		require.ErrorAs(t, err, new(*errors.ErroValidacao), "máximo %d", maximo)
	}
}

func TestLimiteSimultaneoSegura(t *testing.T) {
	t.Parallel()
	limite, err := webservices.NovoLimiteSimultaneo(2)
	require.NoError(t, err)

	liberarA, err := limite.Adquirir(t.Context())
	require.NoError(t, err)
	liberarB, err := limite.Adquirir(t.Context())
	require.NoError(t, err)

	// Lotado: a terceira espera e só entra quando uma vaga volta.
	entrou := make(chan func(), 1)
	go func() {
		liberar, err := limite.Adquirir(t.Context())
		if err == nil {
			entrou <- liberar
		}
	}()
	select {
	case <-entrou:
		t.Fatal("a terceira entrou com o limite lotado")
	case <-time.After(50 * time.Millisecond):
	}

	liberarA()
	select {
	case liberarC := <-entrou:
		liberarC()
	case <-time.After(prazoDeEspera):
		t.Fatal("a terceira não entrou depois de uma vaga voltar")
	}
	liberarB()
}

func TestLimiteSimultaneoCancelarNaEsperaRetorna(t *testing.T) {
	t.Parallel()
	limite, err := webservices.NovoLimiteSimultaneo(1)
	require.NoError(t, err)
	liberar, err := limite.Adquirir(t.Context())
	require.NoError(t, err)

	ctx, cancelar := context.WithCancel(t.Context())
	resultado := make(chan error, 1)
	go func() {
		_, err := limite.Adquirir(ctx)
		resultado <- err
	}()
	cancelar()
	select {
	case err := <-resultado:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(prazoDeEspera):
		t.Fatal("cancelar durante a espera não retornou")
	}

	// Quem cancelou não ficou com a vaga: devolvida a do dono, outra entra.
	liberar()
	liberarOutra, err := limite.Adquirir(t.Context())
	require.NoError(t, err)
	liberarOutra()
}

func TestLimiteSimultaneoContextoJaCanceladoNaoAdquire(t *testing.T) {
	t.Parallel()
	limite, err := webservices.NovoLimiteSimultaneo(1)
	require.NoError(t, err)
	ctx, cancelar := context.WithCancel(t.Context())
	cancelar()

	// Com vaga livre, um contexto cancelado ainda não pode consumir trabalho.
	_, err = limite.Adquirir(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

func TestLimiteSimultaneoLiberarDuasVezesDevolveUmaVaga(t *testing.T) {
	t.Parallel()
	limite, err := webservices.NovoLimiteSimultaneo(1)
	require.NoError(t, err)
	liberar, err := limite.Adquirir(t.Context())
	require.NoError(t, err)
	liberar()
	liberar()

	liberarA, err := limite.Adquirir(t.Context())
	require.NoError(t, err)
	ctx, cancelar := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancelar()
	_, err = limite.Adquirir(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded, "liberar duas vezes criou uma vaga a mais")
	liberarA()
}

// leitorBloqueante segura a leitura até receber sinal, contando quantas estão
// em andamento ao mesmo tempo.
type leitorBloqueante struct {
	emAndamento, picoSimultaneo atomic.Int32
	iniciou                     chan struct{}
	soltar                      chan struct{}
	erro                        error
}

func (l *leitorBloqueante) Obter(context.Context, vo.ChaveStorage) (io.ReadCloser, error) {
	atual := l.emAndamento.Add(1)
	defer l.emAndamento.Add(-1)
	for {
		pico := l.picoSimultaneo.Load()
		if atual <= pico || l.picoSimultaneo.CompareAndSwap(pico, atual) {
			break
		}
	}
	l.iniciou <- struct{}{}
	<-l.soltar
	if l.erro != nil {
		return nil, l.erro
	}
	return io.NopCloser(bytes.NewReader([]byte("docx"))), nil
}

func servicoComLimite(t *testing.T, leitor webservices.LeitorObjetos, extrair webservices.ExtratorDeTexto, maximo int) (*webservices.ServicoConferencia, vo.Dono, uuid.UUID) {
	t.Helper()
	dono := donoDeTeste(t)
	documento := documentoDeTeste(t, dono)
	repo := &repositorioFake{registrador: &registrador{}, documentos: map[uuid.UUID]entity.Documento{documento.ID: documento}}
	documentos, err := documentoservice.NovoServico(repo, 0)
	require.NoError(t, err)
	catalogo, err := conferencia.NovoCatalogo([]conferencia.Revista{{
		Slug: "mercator", Nome: "Mercator", Fonte: "https://exemplo.org",
		Regras: []conferencia.Regra{{Tipo: conferencia.TipoTamanho, MaximoCaracteres: 40000}},
	}})
	require.NoError(t, err)
	limite, err := webservices.NovoLimiteSimultaneo(maximo)
	require.NoError(t, err)
	servico, err := webservices.NovoServicoConferencia(catalogo, documentos, leitor, extrair, limite)
	require.NoError(t, err)
	return servico, dono, documento.ID
}

func extratorSimples([]byte) ([]string, error) { return []string{"Resumo: texto"}, nil }

func TestConferirRespeitaOLimiteDeSimultaneas(t *testing.T) {
	t.Parallel()
	const total, maximo = 6, 2
	leitor := &leitorBloqueante{iniciou: make(chan struct{}, total), soltar: make(chan struct{})}
	servico, dono, id := servicoComLimite(t, leitor, extratorSimples, maximo)

	var grupo sync.WaitGroup
	erros := make(chan error, total)
	for range total {
		grupo.Go(func() {
			_, err := servico.Conferir(t.Context(), dono, id, "mercator")
			erros <- err
		})
	}
	for range maximo {
		select {
		case <-leitor.iniciou:
		case <-time.After(prazoDeEspera):
			t.Fatal("as conferências dentro do limite não começaram")
		}
	}
	select {
	case <-leitor.iniciou:
		t.Fatal("uma conferência além do limite começou a ler o arquivo")
	case <-time.After(100 * time.Millisecond):
	}

	close(leitor.soltar)
	grupo.Wait()
	close(erros)
	for err := range erros {
		require.NoError(t, err)
	}
	require.LessOrEqual(t, int(leitor.picoSimultaneo.Load()), maximo)
}

func TestConferirDevolveAVagaEmErroEEmSucesso(t *testing.T) {
	t.Parallel()
	falhaDeExtracao := func([]byte) ([]string, error) { return nil, errors.NovoErroValidacao("docx", "inválido") }
	casos := []struct {
		nome    string
		erroLer error
		extrair webservices.ExtratorDeTexto
		erro    any
	}{
		{"sucesso", nil, extratorSimples, nil},
		{"erro ao ler o arquivo", errors.Novo("storage fora do ar"), extratorSimples, new(*errors.ErroEnvolvido)},
		{"erro ao extrair o texto", nil, falhaDeExtracao, new(*errors.ErroValidacao)},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			t.Parallel()
			leitor := &leitorBloqueante{iniciou: make(chan struct{}, 4), soltar: make(chan struct{}), erro: caso.erroLer}
			close(leitor.soltar)
			servico, dono, id := servicoComLimite(t, leitor, caso.extrair, 1)

			// Com limite 1, a segunda só roda se a primeira devolveu a vaga.
			for range 2 {
				ctx, cancelar := context.WithTimeout(t.Context(), prazoDeEspera)
				_, err := servico.Conferir(ctx, dono, id, "mercator")
				cancelar()
				if caso.erro == nil {
					require.NoError(t, err)
				} else {
					require.ErrorAs(t, err, caso.erro)
				}
			}
		})
	}
}

func TestConferirCancelarNaEsperaRetorna(t *testing.T) {
	t.Parallel()
	leitor := &leitorBloqueante{iniciou: make(chan struct{}, 4), soltar: make(chan struct{})}
	servico, dono, id := servicoComLimite(t, leitor, extratorSimples, 1)

	primeira := make(chan error, 1)
	go func() {
		_, err := servico.Conferir(t.Context(), dono, id, "mercator")
		primeira <- err
	}()
	<-leitor.iniciou

	ctx, cancelar := context.WithCancel(t.Context())
	segunda := make(chan error, 1)
	go func() {
		_, err := servico.Conferir(ctx, dono, id, "mercator")
		segunda <- err
	}()
	cancelar()
	select {
	case err := <-segunda:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(prazoDeEspera):
		t.Fatal("cancelar durante a espera não retornou")
	}
	require.Equal(t, int32(1), leitor.picoSimultaneo.Load(), "a cancelada não pode ter lido o arquivo")

	close(leitor.soltar)
	require.NoError(t, <-primeira)
}

func TestConferirNaoOcupaVagaSemAutorizacao(t *testing.T) {
	t.Parallel()
	leitor := &leitorBloqueante{iniciou: make(chan struct{}, 4), soltar: make(chan struct{})}
	servico, dono, id := servicoComLimite(t, leitor, extratorSimples, 1)
	primeira := make(chan error, 1)
	go func() {
		_, err := servico.Conferir(t.Context(), dono, id, "mercator")
		primeira <- err
	}()
	<-leitor.iniciou

	// Lotado, mas quem não é dono recebe 404 na hora, sem entrar na fila.
	ctx, cancelar := context.WithTimeout(t.Context(), prazoDeEspera)
	defer cancelar()
	_, err := servico.Conferir(ctx, donoDeTeste(t), id, "mercator")
	require.ErrorAs(t, err, new(*errors.ErroNaoEncontrado))
	_, err = servico.Conferir(ctx, dono, id, "outra")
	require.ErrorAs(t, err, new(*errors.ErroValidacao))

	close(leitor.soltar)
	require.NoError(t, <-primeira)
}

func TestNovoServicoConferenciaExigeLimite(t *testing.T) {
	t.Parallel()
	_, err := webservices.NovoServicoConferencia(&conferencia.Catalogo{}, &documentoservice.Servico{}, &leitorFake{}, extratorSimples, nil)
	require.ErrorAs(t, err, new(*errors.ErroArgumentoNulo))
}
