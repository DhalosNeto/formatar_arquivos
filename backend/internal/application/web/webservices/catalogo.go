package webservices

import (
	"context"

	"github.com/daniel-halos/formatador/internal/application/web/webmodel"
	"github.com/daniel-halos/formatador/internal/domain/ruleset/repository"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// ServicoCatalogo lista os perfis de formatação. O catálogo é global: não há
// dono a conferir.
type ServicoCatalogo struct {
	rulesets repository.CatalogoRulesetRepo
}

// NovoServicoCatalogo cria o serviço de catálogo.
func NovoServicoCatalogo(rulesets repository.CatalogoRulesetRepo) (*ServicoCatalogo, error) {
	if rulesets == nil {
		return nil, errors.NovoErroArgumentoNulo("rulesets")
	}
	return &ServicoCatalogo{rulesets: rulesets}, nil
}

// Listar devolve os perfis disponíveis; lista vazia é [], nunca null.
func (s *ServicoCatalogo) Listar(ctx context.Context) ([]webmodel.RulesetResposta, error) {
	resumos, err := s.rulesets.ListarDisponiveis(ctx)
	if err != nil {
		return nil, errors.Envolver(err, "listar perfis")
	}
	respostas := make([]webmodel.RulesetResposta, 0, len(resumos))
	for _, r := range resumos {
		respostas = append(respostas, webmodel.RulesetResposta{
			ID: r.ID.String(), Slug: r.Slug, Versao: r.Versao, Nome: r.Nome, Fonte: r.Fonte,
		})
	}
	return respostas, nil
}
