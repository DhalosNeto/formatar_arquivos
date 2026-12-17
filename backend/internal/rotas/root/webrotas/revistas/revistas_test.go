package revistas

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/domain/conferencia"
	"github.com/daniel-halos/formatador/internal/domain/documento/entity"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
	"github.com/daniel-halos/formatador/internal/rotas"
	"github.com/daniel-halos/formatador/internal/rotas/sessao"
)

type repoFake struct{ documento entity.Documento }

func (r *repoFake) Inserir(context.Context, entity.Documento) error { return nil }
func (r *repoFake) ListarPorDono(context.Context, vo.Dono, int, int) ([]entity.Documento, error) {
	return nil, nil
}
func (r *repoFake) DefinirChavePreviewPDF(context.Context, vo.Dono, uuid.UUID, vo.ChaveStorage) error {
	return nil
}
func (r *repoFake) ObterPorID(_ context.Context, dono vo.Dono, id uuid.UUID) (entity.Documento, error) {
	if id != r.documento.ID || !dono.PodeAcessar(r.documento.Dono) {
		return entity.Documento{}, errors.NovoErroNaoEncontrado("documento")
	}
	return r.documento, nil
}

type leitorFake struct{ leituras int }

func (l *leitorFake) Obter(context.Context, vo.ChaveStorage) (io.ReadCloser, error) {
	l.leituras++
	return io.NopCloser(bytes.NewReader([]byte("docx"))), nil
}

func TestRotasDeConferencia(t *testing.T) {
	for _, caso := range []struct {
		nome, caminho, cookie string
		status                int
		leituras              int
		contem, naoContem     string
	}{
		{"lista sem sessão", "/v1/revistas", "", 200, 0, `"slug":"teste"`, "regras"},
		{"dono confere", "/v1/documentos/{id}/conferencia?revista=teste", "dono", 200, 1, `"caracteres"`, ""},
		{"sem cookie", "/v1/documentos/{id}/conferencia?revista=teste", "", 404, 0, "", ""},
		{"terceiro", "/v1/documentos/{id}/conferencia?revista=teste", "terceiro", 404, 0, "", ""},
		{"revista desconhecida", "/v1/documentos/{id}/conferencia?revista=outra", "dono", 400, 0, "", ""},
		{"revista ausente", "/v1/documentos/{id}/conferencia", "dono", 400, 0, "", ""},
		{"id inválido", "/v1/documentos/xyz/conferencia?revista=teste", "dono", 400, 0, "", ""},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			sessaoID := uuid.New()
			dono, err := vo.NovoDonoSessao(sessaoID)
			require.NoError(t, err)
			documento, err := entity.NovoDocumento(dono, "artigo.docx", vo.FormatoDocx, 100)
			require.NoError(t, err)
			documentos, err := documentoservice.NovoServico(&repoFake{documento: documento}, 0)
			require.NoError(t, err)
			catalogo, err := conferencia.NovoCatalogo([]conferencia.Revista{{
				Slug: "teste", Nome: "Teste", Fonte: "https://exemplo.org",
				Regras: []conferencia.Regra{{Tipo: conferencia.TipoTamanho, MaximoCaracteres: 100}},
			}})
			require.NoError(t, err)
			leitor := &leitorFake{}
			limite, err := webservices.NovoLimiteSimultaneo(1)
			require.NoError(t, err)
			servico, err := webservices.NovoServicoConferencia(catalogo, documentos, leitor,
				func([]byte) ([]string, error) { return []string{"texto"}, nil }, limite)
			require.NoError(t, err)

			servidor := echo.New()
			rotas.AplicarEmEcho(servidor, Roteador(NovoControlador(servico)), "/v1")
			caminho := bytes.ReplaceAll([]byte(caso.caminho), []byte("{id}"), []byte(documento.ID.String()))
			requisicao := httptest.NewRequestWithContext(t.Context(), http.MethodGet, string(caminho), nil)
			if caso.cookie != "" {
				valor := sessaoID.String()
				if caso.cookie == "terceiro" {
					valor = uuid.New().String()
				}
				requisicao.AddCookie(&http.Cookie{Name: sessao.NomeCookie, Value: valor})
			}
			resposta := httptest.NewRecorder()
			servidor.ServeHTTP(resposta, requisicao)

			require.Equal(t, caso.status, resposta.Code, resposta.Body.String())
			require.Equal(t, caso.leituras, leitor.leituras)
			if caso.contem != "" {
				require.Contains(t, resposta.Body.String(), caso.contem)
			}
			if caso.naoContem != "" {
				require.NotContains(t, resposta.Body.String(), caso.naoContem)
			}
		})
	}
}
