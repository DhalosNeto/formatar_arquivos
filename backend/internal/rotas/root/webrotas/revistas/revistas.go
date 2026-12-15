// Package revistas expõe a conferência de um documento contra uma revista.
package revistas

import (
	"context"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/rotas"
	"github.com/daniel-halos/formatador/internal/rotas/rotasutil"
	"github.com/daniel-halos/formatador/internal/rotas/sessao"
)

// Caminhos das rotas de conferência.
const (
	CaminhoRevistas    = "/revistas"
	CaminhoConferencia = "/documentos/:id/conferencia"
)

// Controlador atende a conferência.
type Controlador struct {
	servico *webservices.ServicoConferencia
}

// NovoControlador cria o controlador de conferência.
func NovoControlador(servico *webservices.ServicoConferencia) *Controlador {
	return &Controlador{servico: servico}
}

// Roteador monta as rotas de conferência.
func Roteador(controlador *Controlador) rotas.Roteador {
	roteador := rotas.NovoRoteador()
	roteador.Adicionar(rotas.Get, CaminhoRevistas, controlador.TratarRevistas)
	roteador.Adicionar(rotas.Get, CaminhoConferencia, controlador.TratarConferencia)
	return roteador
}

// TratarRevistas lista as revistas. Não exige sessão.
func (c *Controlador) TratarRevistas(_ context.Context, _ rotas.Requisicao, resposta rotas.Resposta) error {
	return resposta.Ok(c.servico.Revistas())
}

// TratarConferencia confere um documento do próprio dono.
func (c *Controlador) TratarConferencia(ctx context.Context, requisicao rotas.Requisicao, resposta rotas.Resposta) error {
	id, err := rotasutil.IDDaRota(requisicao, "id")
	if err != nil {
		return rotasutil.TratarErro(ctx, resposta, err)
	}
	dono, err := sessao.Existente(requisicao, "documento")
	if err != nil {
		return rotasutil.TratarErro(ctx, resposta, err)
	}
	resultado, err := c.servico.Conferir(ctx, dono, id, requisicao.ParametroConsulta("revista"))
	if err != nil {
		return rotasutil.TratarErro(ctx, resposta, err)
	}
	// Os detalhes citam trechos do documento: nada de cache compartilhado.
	resposta.DefinirCabecalho("Cache-Control", "no-store")
	return resposta.Ok(resultado)
}
