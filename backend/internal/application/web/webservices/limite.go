package webservices

import (
	"context"
	"sync"

	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// LimiteSimultaneo restringe quantas execuções de um trabalho pesado rodam ao
// mesmo tempo no processo. Cada instância é injetada; não há estado global.
type LimiteSimultaneo struct {
	vagas chan struct{}
}

// NovoLimiteSimultaneo cria um limite de maximo execuções simultâneas.
func NovoLimiteSimultaneo(maximo int) (*LimiteSimultaneo, error) {
	if maximo < 1 {
		return nil, errors.NovoErroValidacao("maximo", "o limite de simultâneas deve ser ao menos 1")
	}
	return &LimiteSimultaneo{vagas: make(chan struct{}, maximo)}, nil
}

// Adquirir espera uma vaga e devolve a função que a libera. Respeita o
// cancelamento de ctx, inclusive com vaga livre. Liberar mais de uma vez
// devolve uma única vaga.
func (l *LimiteSimultaneo) Adquirir(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.Envolver(err, "esperar vaga")
	}
	select {
	case l.vagas <- struct{}{}:
		var uma sync.Once
		return func() { uma.Do(func() { <-l.vagas }) }, nil
	case <-ctx.Done():
		return nil, errors.Envolver(ctx.Err(), "esperar vaga")
	}
}
