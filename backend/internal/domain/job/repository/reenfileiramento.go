package repository

import (
	"context"

	"github.com/daniel-halos/formatador/internal/domain/job/entity"
	"github.com/daniel-halos/formatador/internal/domain/vo"
)

// ReenfileiramentoJobRepo é a porta do DONO para devolver job a pendente.
// Difere de ExecucaoJobRepo.Salvar (porta do worker, sem dono) pelo filtro de
// dono no mesmo comando do compare-and-set.
type ReenfileiramentoJobRepo interface {
	// SalvarDoDono grava status, erro, resultado, progresso, iniciado_em e
	// finalizado_em apenas se o job for do solicitante E o status no banco ainda
	// for statusAtual. Tentativas NÃO é zerado. Zero linhas afetadas é conflito,
	// nunca sucesso silencioso.
	SalvarDoDono(ctx context.Context, solicitante vo.Dono, job entity.Job, statusAtual entity.StatusJob) error
}
