package webmodel

import "github.com/daniel-halos/formatador/internal/domain/conferencia"

// ConferenciaResposta é o resultado da conferência de um documento.
type ConferenciaResposta struct {
	Revista conferencia.Revista  `json:"revista"`
	Achados []conferencia.Achado `json:"achados"`
}
