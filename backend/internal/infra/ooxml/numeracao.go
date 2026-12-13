package ooxml

import (
	"io"
	"maps"
	"slices"
	"strconv"

	"github.com/daniel-halos/formatador/internal/domain/ruleset"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

const (
	parteNumeracao     = "word/cabecalho_numeracao.xml"
	parteRelacoes      = "word/_rels/document.xml.rels"
	idRelacaoNumeracao = "rIdNumeracaoPagina"
	namespaceRelacoes  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

// aplicarNumeracaoPagina cria um cabeçalho com o campo PAGE alinhado à direita
// e o liga à primeira seção; as seguintes o herdam.
//
// Documento que já tem cabeçalho ou rodapé em qualquer seção fica como está: o
// que o autor montou (inclusive numeração própria) não é apagado nem sobreposto.
//
// ponytail: com "cabeçalhos pares e ímpares" ligado, as pares ficam sem número;
// acrescentar a referência "even" quando aparecer um documento assim.
func (documento *Documento) aplicarNumeracaoPagina(numeracao ruleset.NumeracaoPagina) error {
	distancia, errDistancia := vo.CentimetrosParaTwips(numeracao.DistanciaSuperiorCM)
	tamanho, errTamanho := vo.PontosParaMeiosPontos(numeracao.TamanhoPT)
	if errDistancia != nil || errTamanho != nil || distancia > limitePaginaTwips {
		return erroParametrosPagina()
	}

	principal, err := documento.bytesDaParte(parteDocumentoPrincipal)
	if err != nil {
		return err
	}
	_, nos, err := analisarXMLPagina(principal)
	if err != nil {
		return erroXMLPagina()
	}
	var secoes []*noXMLPagina
	for _, no := range nos {
		if ehElementoW(no.nome, "sectPr") && !no.historico {
			if len(filhosW(no, "headerReference"))+len(filhosW(no, "footerReference")) > 0 {
				return nil
			}
			secoes = append(secoes, no)
		}
	}
	// Parte com o mesmo nome, sem referência: sobra de outra ferramenta.
	if len(secoes) == 0 || documento.parte(parteNumeracao) != nil {
		return nil
	}

	referencia := "<" + nomeFilhoParagrafo(secoes[0], "headerReference") +
		` xmlns:w="` + namespaceWord + `" xmlns:r="` + namespaceRelacoes +
		`" w:type="default" r:id="` + idRelacaoNumeracao + `"/>`
	edicoes := []edicaoXMLPagina{inserirConteudoParagrafo(principal, secoes[0], referencia)}
	for _, secao := range secoes {
		for _, margens := range filhosW(secao, "pgMar") {
			texto, err := editarTagPagina(principal, margens, map[string]string{"header": strconv.Itoa(distancia)})
			if err != nil {
				return err
			}
			edicoes = append(edicoes, edicaoXMLPagina{inicio: margens.inicio, fim: margens.fim, texto: texto})
		}
	}
	alterado, err := aplicarEdicoesPagina(principal, edicoes)
	if err != nil {
		return erroXMLPagina()
	}
	if _, _, err := analisarXMLPagina(alterado); err != nil {
		return erroXMLPagina()
	}
	if err := documento.SubstituirParte(parteDocumentoPrincipal, alterado); err != nil {
		return err
	}

	documento.adicionarParte(parteNumeracao, []byte(cabecalhoNumeracao(tamanho)))
	if documento.parte(parteRelacoes) == nil {
		documento.adicionarParte(parteRelacoes, []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			relacaoNumeracao("")+`</Relationships>`))
	} else if err := documento.acrescentarNaRaiz(parteRelacoes, relacaoNumeracao); err != nil {
		return err
	}
	return documento.acrescentarNaRaiz(parteContentTypes, func(prefixo string) string {
		return "<" + prefixo + `Override PartName="/` + parteNumeracao +
			`" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"/>`
	})
}

func relacaoNumeracao(prefixo string) string {
	return "<" + prefixo + `Relationship Id="` + idRelacaoNumeracao + `" Type="` + namespaceRelacoes +
		`/header" Target="cabecalho_numeracao.xml"/>`
}

// O parágrafo zera recuo e espaçamento para não herdar os do estilo Normal.
func cabecalhoNumeracao(meiosPontos int) string {
	tamanho := strconv.Itoa(meiosPontos)
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:hdr xmlns:w="` + namespaceWord + `"><w:p><w:pPr>` +
		`<w:spacing w:before="0" w:after="0" w:line="240" w:lineRule="auto"/>` +
		`<w:ind w:left="0" w:right="0" w:firstLine="0"/><w:jc w:val="right"/></w:pPr>` +
		`<w:fldSimple w:instr=" PAGE "><w:r><w:rPr><w:sz w:val="` + tamanho + `"/><w:szCs w:val="` + tamanho +
		`"/></w:rPr><w:t>1</w:t></w:r></w:fldSimple></w:p></w:hdr>`
}

// acrescentarNaRaiz insere um elemento antes do fecho da raiz, com o prefixo dela.
func (documento *Documento) acrescentarNaRaiz(nome string, elemento func(prefixo string) string) error {
	dados, err := documento.bytesDaParte(nome)
	if err != nil {
		return err
	}
	raiz, _, err := analisarXMLPagina(dados)
	if err != nil || raiz.vazio {
		return errors.NovoErroValidacao("arquivo", "pacote DOCX inválido ou não suportado")
	}
	prefixo, _ := separarQName(raiz.qname)
	if prefixo != "" {
		prefixo += ":"
	}
	alterado, err := aplicarEdicoesPagina(dados, []edicaoXMLPagina{
		{inicio: raiz.fechoInicio, fim: raiz.fechoInicio, texto: []byte(elemento(prefixo))},
	})
	if err != nil {
		return errors.NovoErroAplicacao("não foi possível atualizar o pacote")
	}
	return documento.SubstituirParte(nome, alterado)
}

func (documento *Documento) bytesDaParte(nome string) ([]byte, error) {
	if conteudo, substituida := documento.partesSubstituidas[nome]; substituida {
		return conteudo, nil
	}
	arquivo := documento.parte(nome)
	if arquivo == nil {
		return nil, errors.NovoErroValidacao("arquivo", "pacote DOCX sem uma parte obrigatória")
	}
	leitor, err := arquivo.Open()
	if err != nil {
		return nil, errors.NovoErroValidacao("arquivo", "não foi possível ler uma parte do pacote")
	}
	conteudo, errLeitura := io.ReadAll(io.LimitReader(leitor, limiteXMLPagina+1))
	errFechamento := leitor.Close()
	if errLeitura != nil || errFechamento != nil || len(conteudo) > limiteXMLPagina {
		return nil, errors.NovoErroValidacao("arquivo", "não foi possível ler uma parte do pacote")
	}
	return conteudo, nil
}

// adicionarParte acrescenta uma entrada que o pacote original não tem.
func (documento *Documento) adicionarParte(nome string, conteudo []byte) {
	if documento.partesNovas == nil {
		documento.partesNovas = make(map[string][]byte)
	}
	documento.partesNovas[nome] = conteudo
}

// nomesNovos em ordem fixa, para o pacote salvo ser determinístico.
func (documento *Documento) nomesNovos() []string {
	return slices.Sorted(maps.Keys(documento.partesNovas))
}
