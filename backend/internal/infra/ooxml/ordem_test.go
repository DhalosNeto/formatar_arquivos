package ooxml

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Arquivos de geradores que ignoram a ordem do schema eram recusados inteiros.
func TestAplicarPlanoAceitaPropriedadesForaDeOrdemNaFixture(t *testing.T) {
	original := lerFixture(t, "artigo-desformatado.docx")
	referencias := referenciasDeParagrafoDaFixture(t, original, nil)
	require.Subset(t, referencias, ordinaisDesformatadoComRPrForaDeOrdem)

	doc := abrirParaSubstituicao(t, original)
	require.NoError(t, doc.AplicarPlano(planoSintetico(referencias), MargensComplementares{}))
	saida := salvarSubstituicao(t, doc)

	antes, depois := lerParte(t, original, "word/document.xml"), lerParte(t, saida, "word/document.xml")
	assert.Equal(t, extrairTextosWT(t, antes), extrairTextosWT(t, depois))
	for _, nome := range listarPartes(t, original) {
		if nome != "word/document.xml" {
			assert.Equal(t, lerParte(t, original, nome), lerParte(t, saida, nome), nome)
		}
	}
}

// Cada termo da decisão de reordenar tem o seu caso: só a ordem é tolerada.
func TestAplicarPlanoSoToleraAOrdemDasPropriedades(t *testing.T) {
	casos := []struct {
		nome, paragrafo, esperado string
	}{
		{
			nome:      "rPr fora de ordem é reordenado",
			paragrafo: `<w:p><w:r><w:rPr><w:sz w:val="20"/><w:b/></w:rPr><w:t>a</w:t></w:r></w:p>`,
			esperado:  `<w:b/><w:sz w:val="24"/>`,
		},
		{
			nome:      "pPr fora de ordem é reordenado",
			paragrafo: `<w:p><w:pPr><w:jc w:val="left"/> <w:keepNext/></w:pPr><w:r><w:t>a</w:t></w:r></w:p>`,
			esperado:  `<w:pPr><w:keepNext/>`,
		},
		{nome: "filho repetido", paragrafo: `<w:p><w:r><w:rPr><w:b/><w:sz w:val="20"/><w:b/></w:rPr><w:t>a</w:t></w:r></w:p>`},
		{nome: "filho desconhecido", paragrafo: `<w:p><w:r><w:rPr><w:sz w:val="20"/><w:inventado/></w:rPr><w:t>a</w:t></w:r></w:p>`},
		{nome: "outro namespace", paragrafo: `<w:p><w:r><w:rPr><w:sz w:val="20"/><x:b xmlns:x="urn:x"/></w:rPr><w:t>a</w:t></w:r></w:p>`},
		{nome: "texto solto", paragrafo: `<w:p><w:r><w:rPr><w:sz w:val="20"/>solto<w:b/></w:rPr><w:t>a</w:t></w:r></w:p>`},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			doc := abrirParaSubstituicao(t, docxSintetico(t, alinhamentoFixture(caso.paragrafo+sectPrDiferenteDoPlano)))
			err := doc.AplicarPlano(planoSintetico([]int{0}), MargensComplementares{})
			if caso.esperado == "" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Contains(t, string(lerParte(t, salvarSubstituicao(t, doc), "word/document.xml")), caso.esperado)
		})
	}
}
