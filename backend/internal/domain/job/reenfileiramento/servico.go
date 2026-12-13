// Package reenfileiramento devolve ao dono um job em falhou para pendente.
package reenfileiramento

import (
	"context"

	"github.com/google/uuid"

	"github.com/daniel-halos/formatador/internal/domain/job/consulta"
	"github.com/daniel-halos/formatador/internal/domain/job/entity"
	"github.com/daniel-halos/formatador/internal/domain/job/repository"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

const msgJobSuperado = "existe outro job do mesmo tipo ativo ou mais recente"

// Servico atende o reenfileiramento de job pelo dono.
type Servico struct {
	jobs      repository.ReenfileiramentoJobRepo
	consultas *consulta.Servico
}

// NovoServico monta o serviço de reenfileiramento.
func NovoServico(jobs repository.ReenfileiramentoJobRepo, consultas *consulta.Servico) (*Servico, error) {
	if jobs == nil {
		return nil, errors.NovoErroArgumentoNulo("jobs")
	}
	if consultas == nil {
		return nil, errors.NovoErroArgumentoNulo("consultas")
	}
	return &Servico{jobs: jobs, consultas: consultas}, nil
}

// Reenfileirar devolve a pendente um job em falhou do solicitante.
//
// Job inexistente e job de terceiro devolvem o mesmo ErroNaoEncontrado (leitura
// escopada ao dono). Só o job mais recente de cada tipo é reenfileirável: um
// analisar antigo reativado criaria dois analisar ativos e faria a geração da
// chave de análise regredir.
func (s *Servico) Reenfileirar(ctx context.Context, solicitante vo.Dono, id uuid.UUID) (entity.Job, error) {
	job, err := s.consultas.Obter(ctx, solicitante, id)
	if err != nil {
		return entity.Job{}, err
	}
	statusAnterior := job.Status // antes da mutação: é o que o CAS compara
	if err := job.Reenfileirar(); err != nil {
		return entity.Job{}, err
	}
	irmaos, err := s.consultas.ListarDoDocumento(ctx, solicitante, job.DocumentoID)
	if err != nil {
		return entity.Job{}, err
	}
	for _, outro := range irmaos {
		if outro.ID == job.ID || outro.Tipo != job.Tipo {
			continue
		}
		if !outro.Terminal() || outro.CriadoEm.After(job.CriadoEm) {
			return entity.Job{}, errors.NovoErroConflito(msgJobSuperado)
		}
	}
	if err := s.jobs.SalvarDoDono(ctx, solicitante, job, statusAnterior); err != nil {
		return entity.Job{}, err
	}
	return job, nil
}
