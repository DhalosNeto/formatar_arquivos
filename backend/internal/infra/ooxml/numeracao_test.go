package ooxml

import (
	"strings"
	"testing"

	"github.com/daniel-halos/formatador/internal/domain/ruleset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func planoNumerado() func(*Documento) error {
	plano := planoSintetico(nil)
	plano.Pagina.Numeracao = &ruleset.NumeracaoPagina{DistanciaSuperiorCM: 1, TamanhoPT: 10}
	return func(documento *Documento) error {
		return documento.AplicarPlano(plano, MargensComplementares{})
	}
}

func TestAplicarPlanoNumeraAsPaginas(t *testing.T) {
	original := lerFixture(t, "artigo-desformatado.docx")
	doc := abrirParaSubstituicao(t, original)
	require.NoError(t, planoNumerado()(doc))
	saida := salvarSubstituicao(t, doc)

	principal := string(lerParte(t, saida, "word/document.xml"))
	assert.Contains(t, principal, `r:id="rIdNumeracaoPagina"`)
	assert.Contains(t, principal, `w:header="567"`)
	cabecalho := string(lerParte(t, saida, "word/cabecalho_numeracao.xml"))
	assert.Contains(t, cabecalho, `w:instr=" PAGE "`)
	assert.Contains(t, cabecalho, `<w:jc w:val="right"/>`)
	assert.Contains(t, cabecalho, `<w:sz w:val="20"/>`)
	assert.Contains(t, string(lerParte(t, saida, "word/_rels/document.xml.rels")), `Target="cabecalho_numeracao.xml"`)
	assert.Contains(t, string(lerParte(t, saida, "[Content_Types].xml")), `PartName="/word/cabecalho_numeracao.xml"`)

	// Repetir sobre a saída não duplica nada.
	de_novo := abrirParaSubstituicao(t, saida)
	require.NoError(t, planoNumerado()(de_novo))
	segunda := salvarSubstituicao(t, de_novo)
	assert.Equal(t, 1, strings.Count(string(lerParte(t, segunda, "word/document.xml")), "headerReference"))
}

// Cabeçalho ou rodapé do autor vence: o perfil não apaga nem sobrepõe.
func TestAplicarPlanoNaoNumeraSobreCabecalhoOuRodapeExistente(t *testing.T) {
	for _, referencia := range []string{"headerReference", "footerReference"} {
		t.Run(referencia, func(t *testing.T) {
			secao := `<w:sectPr><w:` + referencia + ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" w:type="default" r:id="rId9"/></w:sectPr>`
			original := docxSintetico(t, alinhamentoFixture(quatroParagrafos+secao))
			doc := abrirParaSubstituicao(t, original)
			require.NoError(t, planoNumerado()(doc))

			principal := string(lerParte(t, salvarSubstituicao(t, doc), "word/document.xml"))
			assert.NotContains(t, principal, "rIdNumeracaoPagina")
		})
	}
}

// Pacote mínimo, sem relacionamentos do documento: a parte é criada.
func TestAplicarPlanoNumeraPacoteSemRelacionamentos(t *testing.T) {
	doc := abrirParaSubstituicao(t, docxSintetico(t, fixtureQuatroParagrafos()))
	require.NoError(t, planoNumerado()(doc))
	saida := salvarSubstituicao(t, doc)

	assert.Contains(t, string(lerParte(t, saida, "word/_rels/document.xml.rels")), "rIdNumeracaoPagina")
}
