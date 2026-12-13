package rulesets

import "github.com/daniel-halos/formatador/internal/rotas"

// Roteador monta as rotas do catálogo.
func Roteador(controlador *Controlador) rotas.Roteador {
	roteador := rotas.NovoRoteador()
	roteador.Adicionar(rotas.Get, Caminho, controlador.TratarListagem)
	return roteador
}
