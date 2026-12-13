package ooxml

import (
	"io"
	"slices"
	"strings"

	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// normalizarOrdemPropriedades põe na ordem do schema o w:pPr e os w:rPr dos
// parágrafos que o plano vai mutar. Há geradores de DOCX que ignoram a ordem, e
// os mutadores, que inserem por posição, recusariam o documento inteiro.
//
// Só a ORDEM é tolerada: bloco com filho desconhecido, repetido, de outro
// namespace ou com texto solto fica como está, para o mutador recusar.
// Referência inválida também é ignorada aqui pelo mesmo motivo.
func (documento *Documento) normalizarOrdemPropriedades(referencias []int) error {
	if len(referencias) == 0 {
		return nil
	}
	conteudo, err := documento.abrirDocumentoPrincipal()
	if err != nil {
		return errors.NovoErroAplicacao("não foi possível ler o documento principal")
	}
	original, errLeitura := io.ReadAll(io.LimitReader(conteudo, limiteXMLPagina+1))
	errFechamento := conteudo.Close()
	if errLeitura != nil || errFechamento != nil {
		return errors.NovoErroAplicacao("não foi possível ler o documento principal")
	}
	corpo, err := corpoXMLParagrafos(original)
	if err != nil {
		return err
	}
	var blocos []*noXMLPagina
	for _, filho := range corpo.filhos {
		if _, bloco := tipoDoElemento(filho.nome); bloco {
			blocos = append(blocos, filho)
		}
	}

	var edicoes []edicaoXMLPagina
	vistas := make(map[int]bool, len(referencias))
	for _, referencia := range referencias {
		if referencia < 0 || referencia >= len(blocos) || vistas[referencia] || !ehElementoW(blocos[referencia].nome, "p") {
			continue
		}
		vistas[referencia] = true
		paragrafo := blocos[referencia]
		for _, ppr := range filhosW(paragrafo, "pPr") {
			edicoes = append(edicoes, reordenarFilhos(original, ppr, ordemPropriedadesParagrafo)...)
		}
		for _, run := range filhosW(paragrafo, "r") {
			for _, rpr := range filhosW(run, "rPr") {
				edicoes = append(edicoes, reordenarFilhos(original, rpr, ordemTipografiaRun)...)
			}
		}
	}
	if len(edicoes) == 0 {
		return nil
	}
	alterado, err := aplicarEdicoesPagina(original, edicoes)
	if err != nil {
		return erroXMLPagina()
	}
	return documento.SubstituirParte(parteDocumentoPrincipal, alterado)
}

// reordenarFilhos devolve a edição que ordena os filhos de pai, ou nil quando
// já estão em ordem ou quando há algo além de ordem errada.
func reordenarFilhos(dados []byte, pai *noXMLPagina, ordem string) []edicaoXMLPagina {
	if pai.vazio || len(pai.filhos) < 2 {
		return nil
	}
	posicao := func(no *noXMLPagina) int { return strings.Index(ordem, "|"+no.nome.Local+"|") }
	vistos := make(map[string]bool, len(pai.filhos))
	fimAnterior := pai.fim
	for _, filho := range pai.filhos {
		if filho.nome.Space != namespaceWord || posicao(filho) < 0 || vistos[filho.nome.Local] ||
			strings.Trim(string(dados[fimAnterior:filho.inicio]), " \t\r\n") != "" {
			return nil
		}
		vistos[filho.nome.Local] = true
		fimAnterior = filho.fechoFim
	}
	if strings.Trim(string(dados[fimAnterior:pai.fechoInicio]), " \t\r\n") != "" {
		return nil
	}
	porOrdem := func(a, b *noXMLPagina) int { return posicao(a) - posicao(b) }
	if slices.IsSortedFunc(pai.filhos, porOrdem) {
		return nil
	}
	var texto []byte
	for _, filho := range slices.SortedFunc(slices.Values(pai.filhos), porOrdem) {
		texto = append(texto, dados[filho.inicio:filho.fechoFim]...)
	}
	return []edicaoXMLPagina{{inicio: pai.filhos[0].inicio, fim: fimAnterior, texto: texto}}
}
