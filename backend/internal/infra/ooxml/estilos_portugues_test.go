package ooxml

import (
	"testing"

	"github.com/daniel-halos/formatador/internal/domain/cdm"
	"github.com/stretchr/testify/assert"
)

// styleIds medidos: o Word em português grava "Ttulo1" (sem o í) e o
// LibreOffice acrescenta "user".
func TestClassificarPorEstiloDocxReconheceTitulosEmPortugues(t *testing.T) {
	casos := []struct {
		estilo string
		papel  cdm.Papel
	}{
		{"Ttulo", cdm.Titulo},
		{"Ttulouser", cdm.Titulo},
		{"Ttulo1", cdm.Secao(1)},
		{"Ttulo2", cdm.Secao(2)},
		{"Ttulo1user", cdm.Secao(1)},
		{"Ttulo9", cdm.Paragrafo},
		{"TtuloX", cdm.Paragrafo},
		{"Subttulo", cdm.Paragrafo},
	}
	for _, caso := range casos {
		t.Run(caso.estilo, func(t *testing.T) {
			bloco := ClassificarPorEstiloDocx(BlocoBruto{Tipo: TipoBlocoBrutoParagrafo, EstiloNomeado: caso.estilo})
			assert.Equal(t, caso.papel, bloco.Papel)
		})
	}
}
