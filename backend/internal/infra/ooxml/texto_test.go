package ooxml

import (
	"slices"
	"strings"
	"testing"
)

func TestLerParagrafos(t *testing.T) {
	const xmlDocumento = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><w:body>` +
		`<w:p><w:r><w:t>Antes </w:t></w:r><w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:txbxContent><w:p><w:r><w:t>Tabela 1. Legenda</w:t></w:r></w:p></w:txbxContent></mc:Choice>` +
		`<mc:Fallback><w:txbxContent><w:p><w:r><w:t>Tabela 1. Legenda</w:t></w:r></w:p></w:txbxContent></mc:Fallback></mc:AlternateContent></w:r><w:r><w:tab/><w:t>depois</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:delText>apagado</w:delText><w:t>célula</w:t><w:br/><w:t>2</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`</w:body></w:document>`

	obtido, err := lerParagrafos(strings.NewReader(xmlDocumento))
	if err != nil {
		t.Fatal(err)
	}
	// A caixa de texto fecha antes do parágrafo que a ancora, e o Fallback
	// repetiria o mesmo texto.
	esperado := []string{"Tabela 1. Legenda", "Antes \tdepois", "célula\n2"}
	if !slices.Equal(obtido, esperado) {
		t.Fatalf("obtido %q, esperava %q", obtido, esperado)
	}
}
