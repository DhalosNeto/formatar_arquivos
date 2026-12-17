package webservices_test

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/domain/conferencia"
	"github.com/daniel-halos/formatador/internal/domain/documento/entity"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

type leitorFake struct{ leituras int }

func (l *leitorFake) Obter(context.Context, vo.ChaveStorage) (io.ReadCloser, error) {
	l.leituras++
	return io.NopCloser(bytes.NewReader([]byte("docx"))), nil
}

func TestConferirDocumento(t *testing.T) {
	t.Parallel()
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

	casos := []struct {
		nome     string
		dono     vo.Dono
		revista  string
		erro     any
		leituras int
	}{
		{"dono confere", dono, "mercator", nil, 1},
		{"outro dono não lê o arquivo", donoDeTeste(t), "mercator", new(*errors.ErroNaoEncontrado), 0},
		{"revista desconhecida", dono, "outra", new(*errors.ErroValidacao), 0},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			leitor := &leitorFake{}
			limite, err := webservices.NovoLimiteSimultaneo(1)
			require.NoError(t, err)
			servico, err := webservices.NovoServicoConferencia(catalogo, documentos, leitor,
				func([]byte) ([]string, error) { return []string{"Resumo: texto"}, nil }, limite)
			require.NoError(t, err)

			resposta, err := servico.Conferir(context.Background(), caso.dono, documento.ID, caso.revista)

			require.Equal(t, caso.leituras, leitor.leituras)
			if caso.erro != nil {
				require.ErrorAs(t, err, caso.erro)
				return
			}
			require.NoError(t, err)
			require.NotEmpty(t, resposta.Achados)
		})
	}
}
