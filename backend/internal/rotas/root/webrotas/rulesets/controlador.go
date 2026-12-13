// Package rulesets expõe o catálogo de perfis de formatação.
package rulesets

import (
	"context"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/rotas"
	"github.com/daniel-halos/formatador/internal/rotas/rotasutil"
)

// Caminho é a rota do catálogo.
const Caminho = "/rulesets"

// Controlador atende o catálogo de perfis.
type Controlador struct {
	servico *webservices.ServicoCatalogo
}

// NovoControlador cria o controlador do catálogo.
func NovoControlador(servico *webservices.ServicoCatalogo) *Controlador {
	return &Controlador{servico: servico}
}

// TratarListagem devolve os perfis disponíveis. Não exige sessão.
func (c *Controlador) TratarListagem(ctx context.Context, _ rotas.Requisicao, resposta rotas.Resposta) error {
	perfis, err := c.servico.Listar(ctx)
	if err != nil {
		return rotasutil.TratarErro(ctx, resposta, err)
	}
	return resposta.Ok(perfis)
}
