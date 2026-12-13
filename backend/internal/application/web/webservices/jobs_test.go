package webservices_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	documentoentity "github.com/daniel-halos/formatador/internal/domain/documento/entity"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/job/consulta"
	jobentity "github.com/daniel-halos/formatador/internal/domain/job/entity"
	"github.com/daniel-halos/formatador/internal/domain/job/reenfileiramento"
	"github.com/daniel-halos/formatador/internal/domain/job/repository"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

type consultaJobsFake struct {
	job  jobentity.Job
	erro error
	ctx  context.Context
	dono vo.Dono
	id   uuid.UUID
}

func (r *consultaJobsFake) ObterPorID(ctx context.Context, dono vo.Dono, id uuid.UUID) (jobentity.Job, error) {
	r.ctx, r.dono, r.id = ctx, dono, id
	return r.job, r.erro
}

func (*consultaJobsFake) ListarPorDocumento(context.Context, vo.Dono, uuid.UUID) ([]jobentity.Job, error) {
	panic("consulta individual não deve listar jobs")
}

// jobsReenfileiraveisFake implementa a leitura escopada e a porta de escrita
// do dono sobre uma lista em memória. SalvarDoDono grava de verdade, com CAS
// por status, para o teste observar o estado final.
type jobsReenfileiraveisFake struct {
	jobs     []jobentity.Job
	dono     vo.Dono
	salvos   int
	erroSalv error
}

func (r *jobsReenfileiraveisFake) ObterPorID(_ context.Context, dono vo.Dono, id uuid.UUID) (jobentity.Job, error) {
	for _, job := range r.jobs {
		if job.ID == id && dono.PodeAcessar(r.dono) {
			return job, nil
		}
	}
	return jobentity.Job{}, errors.NovoErroNaoEncontrado("job")
}

func (r *jobsReenfileiraveisFake) ListarPorDocumento(_ context.Context, dono vo.Dono, documentoID uuid.UUID) ([]jobentity.Job, error) {
	if !dono.PodeAcessar(r.dono) {
		return nil, errors.NovoErroNaoEncontrado("job")
	}
	var lista []jobentity.Job
	for _, job := range r.jobs {
		if job.DocumentoID == documentoID {
			lista = append(lista, job)
		}
	}
	return lista, nil
}

func (r *jobsReenfileiraveisFake) SalvarDoDono(_ context.Context, _ vo.Dono, job jobentity.Job, statusAtual jobentity.StatusJob) error {
	r.salvos++
	if r.erroSalv != nil {
		return r.erroSalv
	}
	for indice := range r.jobs {
		if r.jobs[indice].ID == job.ID && r.jobs[indice].Status == statusAtual {
			r.jobs[indice] = job
			return nil
		}
	}
	return errors.NovoErroConflito("job mudou")
}

var (
	_ repository.ConsultaJobRepo         = (*jobsReenfileiraveisFake)(nil)
	_ repository.ReenfileiramentoJobRepo = (*jobsReenfileiraveisFake)(nil)
)

func montarServicoJob(t *testing.T, repo *jobsReenfileiraveisFake, documento documentoentity.Documento) *webservices.ServicoJob {
	t.Helper()
	docs := &repositorioFake{registrador: &registrador{}, documentos: map[uuid.UUID]documentoentity.Documento{documento.ID: documento}}
	documentos, err := documentoservice.NovoServico(docs, 0)
	require.NoError(t, err)
	consultas, err := consulta.NovoServico(repo, documentos)
	require.NoError(t, err)
	reenfileiramentos, err := reenfileiramento.NovoServico(repo, consultas)
	require.NoError(t, err)
	servico, err := webservices.NovoServicoJob(consultas, reenfileiramentos)
	require.NoError(t, err)
	return servico
}

func TestNovoServicoJobsRecusaDependenciaNula(t *testing.T) {
	t.Parallel()
	repo := &jobsReenfileiraveisFake{}
	docs := &repositorioFake{registrador: &registrador{}}
	documentos, err := documentoservice.NovoServico(docs, 0)
	require.NoError(t, err)
	consultas, err := consulta.NovoServico(repo, documentos)
	require.NoError(t, err)
	reenfileiramentos, err := reenfileiramento.NovoServico(repo, consultas)
	require.NoError(t, err)
	casos := []struct {
		nome              string
		consultas         *consulta.Servico
		reenfileiramentos *reenfileiramento.Servico
		argumento         string
	}{
		{"consultas nulo", nil, reenfileiramentos, "consultas"},
		{"reenfileiramentos nulo", consultas, nil, "reenfileiramentos"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			servico, err := webservices.NovoServicoJob(caso.consultas, caso.reenfileiramentos)
			var nulo *errors.ErroArgumentoNulo
			require.ErrorAs(t, err, &nulo)
			assert.Equal(t, caso.argumento, nulo.Argumento)
			assert.Nil(t, servico)
		})
	}
}

// C3 (aplicação): Reenfileirar devolve o DTO público, sem Resultado.
func TestServicoJobsReenfileirar(t *testing.T) {
	t.Parallel()
	dono := donoDeTeste(t)
	documento := documentoDeTeste(t, dono)
	agora := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	novoFalhado := func() jobentity.Job {
		return jobentity.Job{ID: uuid.New(), DocumentoID: documento.ID, Tipo: jobentity.TipoAnalisar,
			Status: jobentity.StatusFalhou, Tentativas: 2, Progresso: 40, Erro: "falha antiga",
			CriadoEm: agora, IniciadoEm: &agora, FinalizadoEm: &agora,
			Resultado: json.RawMessage(`{"chave_storage":"segredo-interno"}`)}
	}

	t.Run("dono reenfileira job falhou", func(t *testing.T) {
		t.Parallel()
		job := novoFalhado()
		repo := &jobsReenfileiraveisFake{jobs: []jobentity.Job{job}, dono: dono}
		servico := montarServicoJob(t, repo, documento)

		resposta, err := servico.Reenfileirar(context.Background(), dono, job.ID)

		require.NoError(t, err)
		assert.Equal(t, job.ID, resposta.ID)
		assert.Equal(t, "pendente", resposta.Status)
		assert.Zero(t, resposta.Progresso)
		assert.Empty(t, resposta.Erro)
		assert.Nil(t, resposta.IniciadoEm)
		assert.Nil(t, resposta.FinalizadoEm)
		corpo, err := json.Marshal(resposta)
		require.NoError(t, err)
		assert.NotContains(t, string(corpo), "resultado")
		assert.NotContains(t, string(corpo), "segredo-interno")
		assert.Equal(t, jobentity.StatusPendente, repo.jobs[0].Status, "persistido")
	})

	casos := []struct {
		nome   string
		dono   vo.Dono
		id     func(jobentity.Job) uuid.UUID
		mutar  func(*jobentity.Job)
		classe string
	}{
		{"outro dono", donoDeTeste(t), func(j jobentity.Job) uuid.UUID { return j.ID }, nil, "ausente"},
		{"job inexistente", dono, func(jobentity.Job) uuid.UUID { return uuid.New() }, nil, "ausente"},
		{"job concluido", dono, func(j jobentity.Job) uuid.UUID { return j.ID }, func(j *jobentity.Job) { j.Status = jobentity.StatusConcluido }, "conflito"},
		{"job executando", dono, func(j jobentity.Job) uuid.UUID { return j.ID }, func(j *jobentity.Job) { j.Status = jobentity.StatusExecutando }, "conflito"},
		{"id nulo", dono, func(jobentity.Job) uuid.UUID { return uuid.Nil }, nil, "validacao"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			t.Parallel()
			job := novoFalhado()
			if caso.mutar != nil {
				caso.mutar(&job)
			}
			repo := &jobsReenfileiraveisFake{jobs: []jobentity.Job{job}, dono: dono}
			servico := montarServicoJob(t, repo, documento)

			resposta, err := servico.Reenfileirar(context.Background(), caso.dono, caso.id(job))

			require.Error(t, err)
			assert.Zero(t, resposta.ID)
			assert.Zero(t, repo.salvos, "nenhuma escrita")
			switch caso.classe {
			case "ausente":
				exigirNaoEncontrado(t, err)
			case "conflito":
				exigirConflito(t, err)
			case "validacao":
				exigirValidacao(t, err)
			}
		})
	}
}

func TestServicoJobsObter(t *testing.T) {
	t.Parallel()
	dono := donoDeTeste(t)
	documento := documentoDeTeste(t, dono)
	agora := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	job := jobentity.Job{ID: uuid.New(), DocumentoID: documento.ID, Tipo: jobentity.TipoAnalisar,
		Status: jobentity.StatusFalhou, Progresso: 42, Erro: "falha no processamento",
		CriadoEm: agora, IniciadoEm: &agora, FinalizadoEm: &agora,
		Resultado: json.RawMessage(`{"chave_storage":"segredo-interno"}`)}
	falha := errors.NovoErroAplicacao("indisponibilidade do repositório")
	casos := []struct {
		nome   string
		dono   vo.Dono
		id     uuid.UUID
		erro   error
		codigo string
	}{
		{"proprio dono", dono, job.ID, nil, ""},
		{"outro dono", donoDeTeste(t), job.ID, nil, "ausente"},
		{"job ausente", dono, job.ID, errors.NovoErroNaoEncontrado("job"), "ausente"},
		{"falha de consulta", dono, job.ID, falha, "interno"},
		{"identificador nulo", dono, uuid.Nil, nil, "validacao"},
		{"dono vazio", vo.Dono{}, job.ID, nil, "validacao"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			repo := &repositorioFake{registrador: &registrador{}, documentos: map[uuid.UUID]documentoentity.Documento{documento.ID: documento}}
			documentos, err := documentoservice.NovoServico(repo, 0)
			require.NoError(t, err)
			jobs := &consultaJobsFake{job: job, erro: caso.erro}
			consultas, err := consulta.NovoServico(jobs, documentos)
			require.NoError(t, err)
			reenfileiramentos, err := reenfileiramento.NovoServico(&jobsReenfileiraveisFake{}, consultas)
			require.NoError(t, err)
			servico, err := webservices.NovoServicoJob(consultas, reenfileiramentos)
			require.NoError(t, err)
			ctx, cancelar := context.WithCancel(context.Background())
			defer cancelar()
			resposta, err := servico.Obter(ctx, caso.dono, caso.id)
			switch caso.codigo {
			case "ausente":
				exigirNaoEncontrado(t, err)
				assert.Equal(t, "job não encontrado", err.Error())
			case "interno":
				assert.ErrorIs(t, err, falha)
			case "validacao":
				var invalido *errors.ErroValidacao
				assert.ErrorAs(t, err, &invalido)
				assert.Nil(t, jobs.ctx)
			default:
				require.NoError(t, err)
				assert.Equal(t, job.ID, resposta.ID)
				assert.Equal(t, documento.ID, resposta.DocumentoID)
				assert.Equal(t, "analisar", resposta.Tipo)
				assert.Equal(t, "falhou", resposta.Status)
				assert.Equal(t, 42, resposta.Progresso)
				assert.Equal(t, job.Erro, resposta.Erro)
				assert.Equal(t, agora, resposta.CriadoEm)
				assert.Equal(t, &agora, resposta.IniciadoEm)
				assert.Equal(t, &agora, resposta.FinalizadoEm)
				assert.Same(t, ctx, jobs.ctx)
				assert.True(t, jobs.dono.PodeAcessar(dono))
				assert.Equal(t, job.ID, jobs.id)
				corpo, err := json.Marshal(resposta)
				require.NoError(t, err)
				assert.NotContains(t, string(corpo), "resultado")
				assert.NotContains(t, string(corpo), "segredo-interno")
			}
		})
	}
}
