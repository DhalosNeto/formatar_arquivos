// RED (TDD) do recorte f3-reenfileiramento-com-dono (C1/C2).
//
// Espera-se falha de COMPILAÇÃO até o codador entregar
// domain/job/repository/reenfileiramento.go (ReenfileiramentoJobRepo) e
// domain/job/reenfileiramento/servico.go (NovoServico, Servico.Reenfileirar).
package reenfileiramento

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	documentoentity "github.com/daniel-halos/formatador/internal/domain/documento/entity"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/job/consulta"
	"github.com/daniel-halos/formatador/internal/domain/job/entity"
	"github.com/daniel-halos/formatador/internal/domain/job/repository"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// documentosFake autoriza por dono, como o adaptador real faz no WHERE.
type documentosFake struct {
	documentos map[uuid.UUID]documentoentity.Documento
}

func (r *documentosFake) ObterPorID(_ context.Context, dono vo.Dono, id uuid.UUID) (documentoentity.Documento, error) {
	documento, ok := r.documentos[id]
	if !ok || !dono.PodeAcessar(documento.Dono) {
		return documentoentity.Documento{}, errors.NovoErroNaoEncontrado("documento")
	}
	return documento, nil
}

func (r *documentosFake) Inserir(context.Context, documentoentity.Documento) error {
	panic("reenfileiramento não insere documento")
}

func (r *documentosFake) ListarPorDono(context.Context, vo.Dono, int, int) ([]documentoentity.Documento, error) {
	panic("reenfileiramento não lista documentos")
}

func (r *documentosFake) DefinirChavePreviewPDF(context.Context, vo.Dono, uuid.UUID, vo.ChaveStorage) error {
	panic("reenfileiramento não escreve preview")
}

// consultaJobsFake filtra por dono do DOCUMENTO do job (a prova real de A7) e
// conta leituras para provar "antes de qualquer I/O" (A8).
type consultaJobsFake struct {
	documentos *documentosFake
	jobs       []entity.Job
	erroListar error
	leituras   int
}

func (r *consultaJobsFake) ObterPorID(_ context.Context, dono vo.Dono, id uuid.UUID) (entity.Job, error) {
	r.leituras++
	for _, job := range r.jobs {
		if job.ID != id {
			continue
		}
		if documento, ok := r.documentos.documentos[job.DocumentoID]; ok && dono.PodeAcessar(documento.Dono) {
			return job, nil
		}
	}
	return entity.Job{}, errors.NovoErroNaoEncontrado("job")
}

func (r *consultaJobsFake) ListarPorDocumento(_ context.Context, dono vo.Dono, documentoID uuid.UUID) ([]entity.Job, error) {
	r.leituras++
	if r.erroListar != nil {
		return nil, r.erroListar
	}
	documento, ok := r.documentos.documentos[documentoID]
	if !ok || !dono.PodeAcessar(documento.Dono) {
		return nil, errors.NovoErroNaoEncontrado("job")
	}
	var lista []entity.Job
	for _, job := range r.jobs {
		if job.DocumentoID == documentoID {
			lista = append(lista, job)
		}
	}
	return lista, nil
}

// reenfileiramentoFake captura exatamente o que o serviço entrega à porta.
type reenfileiramentoFake struct {
	chamadas    int
	solicitante vo.Dono
	job         entity.Job
	statusAtual entity.StatusJob
	erro        error
}

func (r *reenfileiramentoFake) SalvarDoDono(_ context.Context, solicitante vo.Dono, job entity.Job, statusAtual entity.StatusJob) error {
	r.chamadas++
	r.solicitante, r.job, r.statusAtual = solicitante, job, statusAtual
	return r.erro
}

var _ repository.ReenfileiramentoJobRepo = (*reenfileiramentoFake)(nil)

type pilha struct {
	servico    *Servico
	repo       *reenfileiramentoFake
	consultas  *consultaJobsFake
	dono       vo.Dono
	documento  documentoentity.Documento
	baseTempo  time.Time
	servicoDoc *documentoservice.Servico
}

func novaPilha(t *testing.T) pilha {
	t.Helper()
	id, err := vo.NovoDonoSessao(uuid.New())
	require.NoError(t, err)
	documento, err := documentoentity.NovoDocumento(id, "artigo.docx", vo.FormatoDocx, 4096)
	require.NoError(t, err)
	docs := &documentosFake{documentos: map[uuid.UUID]documentoentity.Documento{documento.ID: documento}}
	servicoDoc, err := documentoservice.NovoServico(docs, 0)
	require.NoError(t, err)
	consultaRepo := &consultaJobsFake{documentos: docs}
	consultas, err := consulta.NovoServico(consultaRepo, servicoDoc)
	require.NoError(t, err)
	repo := &reenfileiramentoFake{}
	servico, err := NovoServico(repo, consultas)
	require.NoError(t, err)
	return pilha{servico: servico, repo: repo, consultas: consultaRepo, dono: id, documento: documento,
		baseTempo: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC), servicoDoc: servicoDoc}
}

// job devolve um job do documento da pilha; minutos desloca CriadoEm.
func (p pilha) job(tipo entity.TipoJob, status entity.StatusJob, minutos int) entity.Job {
	job := entity.Job{
		ID: uuid.New(), DocumentoID: p.documento.ID, Tipo: tipo, Status: status,
		CriadoEm: p.baseTempo.Add(time.Duration(minutos) * time.Minute),
	}
	if tipo == entity.TipoFormatar {
		ruleset := uuid.New()
		job.RulesetID = &ruleset
	}
	return job
}

func (p pilha) plantar(jobs ...entity.Job) { p.consultas.jobs = append(p.consultas.jobs, jobs...) }

// falhado é um job em falhou com estado sujo para provar a limpeza.
func (p pilha) falhado(tipo entity.TipoJob, minutos int) entity.Job {
	job := p.job(tipo, entity.StatusFalhou, minutos)
	iniciado, finalizado := job.CriadoEm.Add(time.Second), job.CriadoEm.Add(time.Minute)
	job.Tentativas, job.Progresso, job.Erro = 2, 40, "falha anterior"
	job.Resultado = []byte(`{"chave_formatado":"segredo"}`)
	job.IniciadoEm, job.FinalizadoEm = &iniciado, &finalizado
	return job
}

func exigirConflito(t *testing.T, err error) {
	t.Helper()
	var conflito *errors.ErroConflito
	require.ErrorAsf(t, err, &conflito, "esperava ErroConflito, obteve %T: %v", err, err)
}

// A9
func TestNovoServicoRecusaDependenciaNula(t *testing.T) {
	t.Parallel()
	p := novaPilha(t)
	consultas, err := consulta.NovoServico(p.consultas, p.servicoDoc)
	require.NoError(t, err)
	casos := []struct {
		nome      string
		jobs      repository.ReenfileiramentoJobRepo
		consultas *consulta.Servico
		argumento string
	}{
		{"jobs nulo", nil, consultas, "jobs"},
		{"consultas nulo", &reenfileiramentoFake{}, nil, "consultas"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			servico, err := NovoServico(caso.jobs, caso.consultas)
			assert.Nil(t, servico)
			var nulo *errors.ErroArgumentoNulo
			require.ErrorAs(t, err, &nulo)
			assert.Equal(t, caso.argumento, nulo.Argumento)
		})
	}
}

// A4, A10 (os dois tipos) e A31(v)
func TestReenfileirarJobFalhouDoDono(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nome  string
		tipo  entity.TipoJob
		outro func(p pilha) []entity.Job
	}{
		{"formatar falhou", entity.TipoFormatar, nil},
		{"analisar falhou (A10)", entity.TipoAnalisar, nil},
		{"analisar falhou com job formatar ativo de outro tipo (A31 v)", entity.TipoAnalisar, func(p pilha) []entity.Job {
			return []entity.Job{p.job(entity.TipoFormatar, entity.StatusPendente, 5), p.job(entity.TipoFormatar, entity.StatusExecutando, 6)}
		}},
		{"formatar falhou com analisar ativo de outro tipo (A31 v)", entity.TipoFormatar, func(p pilha) []entity.Job {
			return []entity.Job{p.job(entity.TipoAnalisar, entity.StatusPendente, 5)}
		}},
		{"falhou e o mais recente; ha anterior terminal do mesmo tipo", entity.TipoAnalisar, func(p pilha) []entity.Job {
			return []entity.Job{p.job(entity.TipoAnalisar, entity.StatusConcluido, -10), p.job(entity.TipoAnalisar, entity.StatusCancelado, -5)}
		}},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			t.Parallel()
			p := novaPilha(t)
			alvo := p.falhado(caso.tipo, 0)
			p.plantar(alvo)
			if caso.outro != nil {
				p.plantar(caso.outro(p)...)
			}

			job, err := p.servico.Reenfileirar(context.Background(), p.dono, alvo.ID)

			require.NoError(t, err)
			assert.Equal(t, entity.StatusPendente, job.Status)
			assert.Equal(t, alvo.ID, job.ID)
			assert.Empty(t, job.Erro)
			assert.Nil(t, job.Resultado)
			assert.Zero(t, job.Progresso)
			assert.Nil(t, job.IniciadoEm)
			assert.Nil(t, job.FinalizadoEm)
			assert.Equal(t, 2, job.Tentativas, "tentativas não é zerado")

			require.Equal(t, 1, p.repo.chamadas)
			assert.Equal(t, entity.StatusFalhou, p.repo.statusAtual, "A4: status ANTES da mutação")
			assert.Equal(t, entity.StatusPendente, p.repo.job.Status)
			assert.Equal(t, alvo.ID, p.repo.job.ID)
			assert.True(t, p.repo.solicitante.Igual(p.dono), "o solicitante chega à porta")
		})
	}
}

// A5, A6 (um termo por status), e demais status que nao sao falhou.
func TestReenfileirarStatusInvalidoEConflitoSemEscrita(t *testing.T) {
	t.Parallel()
	for _, status := range []entity.StatusJob{entity.StatusConcluido, entity.StatusExecutando, entity.StatusPendente, entity.StatusCancelado} {
		t.Run(status.String(), func(t *testing.T) {
			t.Parallel()
			p := novaPilha(t)
			alvo := p.job(entity.TipoFormatar, status, 0)
			p.plantar(alvo)

			job, err := p.servico.Reenfileirar(context.Background(), p.dono, alvo.ID)

			exigirConflito(t, err)
			assert.Zero(t, p.repo.chamadas)
			assert.Equal(t, entity.Job{}, job)
		})
	}
}

// A7: inexistente e de terceiro devolvem o MESMO erro, sem escrita.
func TestReenfileirarInexistenteEDeTerceiroSaoIndistinguiveis(t *testing.T) {
	t.Parallel()
	p := novaPilha(t)
	alvo := p.falhado(entity.TipoFormatar, 0)
	p.plantar(alvo)
	terceiro, err := vo.NovoDonoSessao(uuid.New())
	require.NoError(t, err)

	casos := []struct {
		nome        string
		solicitante vo.Dono
		id          uuid.UUID
	}{
		{"job inexistente", p.dono, uuid.New()},
		{"job de outro dono", terceiro, alvo.ID},
	}
	var mensagens []string
	for _, caso := range casos {
		_, err := p.servico.Reenfileirar(context.Background(), caso.solicitante, caso.id)
		var ausente *errors.ErroNaoEncontrado
		require.ErrorAsf(t, err, &ausente, "%s: %v", caso.nome, err)
		mensagens = append(mensagens, err.Error())
		assert.NotContains(t, err.Error(), caso.id.String())
	}
	assert.Equal(t, mensagens[0], mensagens[1], "mesmo erro nos dois casos")
	assert.Zero(t, p.repo.chamadas)
}

// A8: um termo por caso, antes de qualquer I/O.
func TestReenfileirarValidaDonoEIDAntesDeIO(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nome  string
		dono  func(vo.Dono) vo.Dono
		id    uuid.UUID
		campo string
	}{
		{"dono vazio", func(vo.Dono) vo.Dono { return vo.Dono{} }, uuid.New(), "dono"},
		{"id nulo", func(d vo.Dono) vo.Dono { return d }, uuid.Nil, "id"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			t.Parallel()
			p := novaPilha(t)
			_, err := p.servico.Reenfileirar(context.Background(), caso.dono(p.dono), caso.id)
			var invalido *errors.ErroValidacao
			require.ErrorAs(t, err, &invalido)
			require.Len(t, invalido.Campos, 1)
			assert.Equal(t, caso.campo, invalido.Campos[0].Campo)
			assert.Zero(t, p.consultas.leituras, "nenhuma leitura")
			assert.Zero(t, p.repo.chamadas)
		})
	}
}

// A31 (i)-(iv): um caso por termo da guarda de concorrencia.
func TestReenfileirarGuardaDeConcorrenciaUmCasoPorTermo(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nome  string
		tipo  entity.TipoJob
		outro func(p pilha) entity.Job
	}{
		{"i: analisar com outro analisar pendente", entity.TipoAnalisar, func(p pilha) entity.Job {
			return p.job(entity.TipoAnalisar, entity.StatusPendente, -5)
		}},
		{"ii: analisar com outro analisar executando", entity.TipoAnalisar, func(p pilha) entity.Job {
			return p.job(entity.TipoAnalisar, entity.StatusExecutando, -5)
		}},
		{"iii: analisar com analisar MAIS RECENTE concluido", entity.TipoAnalisar, func(p pilha) entity.Job {
			return p.job(entity.TipoAnalisar, entity.StatusConcluido, 5)
		}},
		{"iii-b: analisar com analisar mais recente falhou", entity.TipoAnalisar, func(p pilha) entity.Job {
			return p.job(entity.TipoAnalisar, entity.StatusFalhou, 5)
		}},
		{"iii-c: analisar com analisar mais recente cancelado", entity.TipoAnalisar, func(p pilha) entity.Job {
			return p.job(entity.TipoAnalisar, entity.StatusCancelado, 5)
		}},
		{"iv: formatar com outro formatar pendente", entity.TipoFormatar, func(p pilha) entity.Job {
			return p.job(entity.TipoFormatar, entity.StatusPendente, -5)
		}},
		{"iv-b: formatar com outro formatar executando", entity.TipoFormatar, func(p pilha) entity.Job {
			return p.job(entity.TipoFormatar, entity.StatusExecutando, -5)
		}},
		{"iv-c: formatar com formatar mais recente concluido", entity.TipoFormatar, func(p pilha) entity.Job {
			return p.job(entity.TipoFormatar, entity.StatusConcluido, 5)
		}},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			t.Parallel()
			p := novaPilha(t)
			alvo := p.falhado(caso.tipo, 0)
			p.plantar(alvo, caso.outro(p))

			job, err := p.servico.Reenfileirar(context.Background(), p.dono, alvo.ID)

			exigirConflito(t, err)
			assert.Zero(t, p.repo.chamadas, "nenhuma chamada a SalvarDoDono")
			assert.NotEqual(t, entity.StatusPendente, job.Status)
		})
	}
}

// A guarda usa a leitura escopada e propaga a falha dela sem escrever.
func TestReenfileirarFalhaNaListagemDaGuardaNaoEscreve(t *testing.T) {
	t.Parallel()
	p := novaPilha(t)
	alvo := p.falhado(entity.TipoAnalisar, 0)
	p.plantar(alvo)
	falha := errors.NovoErroAplicacao("banco indisponível")
	p.consultas.erroListar = falha

	_, err := p.servico.Reenfileirar(context.Background(), p.dono, alvo.ID)

	require.ErrorIs(t, err, falha)
	assert.Zero(t, p.repo.chamadas)
}

// A33: CAS perdido propaga conflito sem mascarar como sucesso.
func TestReenfileirarPropagaConflitoDoCompareAndSet(t *testing.T) {
	t.Parallel()
	p := novaPilha(t)
	alvo := p.falhado(entity.TipoAnalisar, 0)
	p.plantar(alvo)
	p.repo.erro = errors.NovoErroConflito("job mudou")

	job, err := p.servico.Reenfileirar(context.Background(), p.dono, alvo.ID)

	exigirConflito(t, err)
	assert.Equal(t, 1, p.repo.chamadas)
	assert.NotEqual(t, entity.StatusPendente, job.Status, "o chamador não recebe job reenfileirado")
	assert.Equal(t, entity.StatusFalhou, p.consultas.jobs[0].Status, "o job plantado segue falhou")
}

// A25: a terminalidade de concluido fica intacta.
func TestConcluidoSegueTerminal(t *testing.T) {
	t.Parallel()
	assert.False(t, entity.StatusConcluido.PodeTransitarPara(entity.StatusPendente))
	job := entity.Job{ID: uuid.New(), Status: entity.StatusConcluido}
	exigirConflito(t, job.Reenfileirar())
	assert.Equal(t, entity.StatusConcluido, job.Status)
}
