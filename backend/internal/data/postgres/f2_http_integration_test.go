//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daniel-halos/formatador/internal/application/web/webmodel"
	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/domain/cdm"
	"github.com/daniel-halos/formatador/internal/domain/documento/entity"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/job/consulta"
	"github.com/daniel-halos/formatador/internal/domain/job/reenfileiramento"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/rotas"
	"github.com/daniel-halos/formatador/internal/rotas/root/webrotas/documentos"
	"github.com/daniel-halos/formatador/internal/rotas/root/webrotas/jobs"
	"github.com/daniel-halos/formatador/internal/rotas/sessao"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
)

func TestF2CorrecaoEConsultaJobHTTPComPostgres(t *testing.T) {
	ctx := context.Background()
	sessaoID := uuid.New()
	dono, err := vo.NovoDonoSessao(sessaoID)
	require.NoError(t, err)
	documento := inserirDocumento(ctx, t, dono, 100)
	bloco, err := cdm.NovoBloco(cdm.Paragrafo, "Texto que deve ser preservado", 0.4, cdm.OrigemHeuristica, 0)
	require.NoError(t, err)
	dados, err := cdm.NovoIndice([]cdm.Bloco{bloco}).Serializar()
	require.NoError(t, err)
	require.NoError(t, gerente.DocumentosInternos().DefinirCDM(ctx, documento.ID, dados, entity.StatusRecebido, entity.StatusAnalisado))
	idJob := inserirJobFixtureSQL(ctx, t, documento.ID)
	_, err = bancoSQL.ExecContext(ctx, `UPDATE jobs SET resultado='{"chave":"PRIVADO-STORAGE"}'::jsonb WHERE id=$1`, idJob)
	require.NoError(t, err)
	dominio, err := documentoservice.NovoServicoEstrutura(gerente.Estruturas())
	require.NoError(t, err)
	aplicacao, err := webservices.NovoServicoEstrutura(dominio)
	require.NoError(t, err)
	servicoDocumento, err := documentoservice.NovoServico(gerente.Documentos(), 0)
	require.NoError(t, err)
	consultas, err := consulta.NovoServico(gerente.JobsConsulta(), servicoDocumento)
	require.NoError(t, err)
	reenfileiramentos, err := reenfileiramento.NovoServico(gerente.JobsReenfileiramento(), consultas)
	require.NoError(t, err)
	servicoJob, err := webservices.NovoServicoJob(consultas, reenfileiramentos)
	require.NoError(t, err)
	servidor := echo.New()
	rotas.AplicarEmEcho(servidor, documentos.Roteador(documentos.NovoControlador(nil, nil, aplicacao, nil), 1<<20), "/v1")
	rotas.AplicarEmEcho(servidor, jobs.Roteador(jobs.NovoControlador(servicoJob)), "/v1")
	chamar := func(metodo, caminho, corpo, cookie string) *httptest.ResponseRecorder {
		requisicao := httptest.NewRequest(metodo, caminho, strings.NewReader(corpo))
		requisicao.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			requisicao.AddCookie(&http.Cookie{Name: sessao.NomeCookie, Value: cookie})
		}
		resposta := httptest.NewRecorder()
		servidor.ServeHTTP(resposta, requisicao)
		return resposta
	}
	caminho := "/v1/documentos/" + documento.ID.String() + "/estrutura"
	resposta := chamar(http.MethodPatch, caminho, `{"ref_xml":0,"papel":"titulo"}`, sessaoID.String())
	require.Equal(t, 200, resposta.Code, resposta.Body.String())
	var publico webmodel.EstruturaResposta
	require.NoError(t, json.Unmarshal(resposta.Body.Bytes(), &publico))
	require.Equal(t, "usuario", publico.Blocos[0].Origem)
	salvo, err := gerente.Documentos().ObterPorID(ctx, dono, documento.ID)
	require.NoError(t, err)
	indice, err := cdm.Desserializar(salvo.CDM)
	require.NoError(t, err)
	require.Equal(t, bloco.TextoResumo, indice.Blocos[0].TextoResumo)
	reclassificado, err := indice.Blocos[0].Reclassificar(cdm.Paragrafo, 0.8, cdm.OrigemHeuristica)
	require.NoError(t, err)
	require.Equal(t, indice.Blocos[0], reclassificado)
	for _, cookie := range []string{"", uuid.New().String()} {
		require.Equal(t, 404, chamar(http.MethodPatch, caminho, `{"ref_xml":0,"papel":"resumo"}`, cookie).Code)
		alheio := chamar(http.MethodGet, "/v1/jobs/"+idJob.String(), "", cookie)
		ausente := chamar(http.MethodGet, "/v1/jobs/"+uuid.New().String(), "", cookie)
		require.Equal(t, 404, alheio.Code)
		require.Equal(t, ausente.Body.String(), alheio.Body.String())
	}
	resposta = chamar(http.MethodGet, "/v1/jobs/"+idJob.String(), "", sessaoID.String())
	require.Equal(t, 200, resposta.Code, resposta.Body.String())
	require.NotContains(t, resposta.Body.String(), "PRIVADO-STORAGE")
	require.NotContains(t, resposta.Body.String(), "resultado")
}

// POST /v1/jobs/{id}/reenfileirar de ponta a ponta com Postgres real
// (A1/A2/A11/A12/A13): dono reenfileira, terceiro e ausente indistinguíveis,
// concluido é 409, e a linha do terceiro não muda.
func TestF3ReenfileirarJobHTTPComPostgres(t *testing.T) {
	ctx := context.Background()
	sessaoID := uuid.New()
	dono, err := vo.NovoDonoSessao(sessaoID)
	require.NoError(t, err)
	documento := inserirDocumento(ctx, t, dono, 100)
	servicoDocumento, err := documentoservice.NovoServico(gerente.Documentos(), 0)
	require.NoError(t, err)
	consultas, err := consulta.NovoServico(gerente.JobsConsulta(), servicoDocumento)
	require.NoError(t, err)
	reenfileiramentos, err := reenfileiramento.NovoServico(gerente.JobsReenfileiramento(), consultas)
	require.NoError(t, err)
	servicoJob, err := webservices.NovoServicoJob(consultas, reenfileiramentos)
	require.NoError(t, err)
	servidor := echo.New()
	rotas.AplicarEmEcho(servidor, jobs.Roteador(jobs.NovoControlador(servicoJob)), "/v1")
	postar := func(id uuid.UUID, cookie string) *httptest.ResponseRecorder {
		requisicao := httptest.NewRequest(http.MethodPost, "/v1/jobs/"+id.String()+"/reenfileirar", nil)
		if cookie != "" {
			requisicao.AddCookie(&http.Cookie{Name: sessao.NomeCookie, Value: cookie})
		}
		resposta := httptest.NewRecorder()
		servidor.ServeHTTP(resposta, requisicao)
		return resposta
	}
	statusNoBanco := func(id uuid.UUID) string {
		var status string
		require.NoError(t, bancoSQL.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id=$1`, id).Scan(&status))
		return status
	}

	falhado := semearJobFalhadoSQL(ctx, t, documento.ID)
	for _, cookie := range []string{"", uuid.NewString()} {
		alheio := postar(falhado, cookie)
		ausente := postar(uuid.New(), cookie)
		require.Equal(t, 404, alheio.Code)
		require.Equal(t, ausente.Body.String(), alheio.Body.String())
		require.Equal(t, "falhou", statusNoBanco(falhado), "terceiro não reenfileira")
	}

	resposta := postar(falhado, sessaoID.String())
	require.Equal(t, 202, resposta.Code, resposta.Body.String())
	var publico webmodel.JobResposta
	require.NoError(t, json.Unmarshal(resposta.Body.Bytes(), &publico))
	require.Equal(t, "pendente", publico.Status)
	require.NotContains(t, resposta.Body.String(), "antiga")
	require.NotContains(t, resposta.Body.String(), "resultado")
	require.Equal(t, "pendente", statusNoBanco(falhado))

	// pendente já não é falhou: segundo POST é 409 e a linha não muda.
	require.Equal(t, 409, postar(falhado, sessaoID.String()).Code)

	concluido := inserirJobFixtureComStatusSQL(ctx, t, documento.ID, "concluido", 1, 100, nil)
	conflito := postar(concluido, sessaoID.String())
	require.Equal(t, 409, conflito.Code)
	require.NotContains(t, conflito.Body.String(), concluido.String())
	require.Equal(t, "concluido", statusNoBanco(concluido))
}
