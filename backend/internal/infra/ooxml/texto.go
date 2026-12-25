package ooxml

import (
	"encoding/xml"
	"io"
	"strings"

	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// limiteDocumentoXML barra pacote que se descomprime sem fim.
const limiteDocumentoXML = 64 << 20

const nsCompatibilidade = "http://schemas.openxmlformats.org/markup-compatibility/2006"

// Paragrafos devolve o texto de cada w:p de um DOCX, inclusive os de tabelas e
// caixas de texto. O conteúdo é do usuário: não pode ir para log nem erro.
func Paragrafos(r io.ReaderAt, tamanho int64) ([]string, error) {
	documento, err := Abrir(r, tamanho)
	if err != nil {
		return nil, err
	}
	conteudo, err := documento.abrirDocumentoPrincipal()
	if err != nil {
		return nil, err
	}
	defer func() { _ = conteudo.Close() }()
	return lerParagrafos(io.LimitReader(conteudo, limiteDocumentoXML))
}

// Tetos de forma: parágrafo dentro de parágrafo só ocorre em caixa de texto, e
// nenhum artigo real passa de algumas dezenas de milhares de parágrafos.
const (
	profundidadeMaximaParagrafos = 32
	maximoParagrafos             = 200000
)

func lerParagrafos(conteudo io.Reader) ([]string, error) {
	decodificador := xml.NewDecoder(conteudo)
	var paragrafos []string
	// Pilha: uma caixa de texto abre parágrafo dentro de parágrafo.
	var abertos []*strings.Builder
	dentroDeTexto := false
	for {
		token, err := decodificador.Token()
		if errors.E(err, io.EOF) {
			return paragrafos, nil
		}
		if err != nil {
			return nil, erroDocumentoMalformado()
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Space == nsCompatibilidade && t.Name.Local == "Fallback":
				if err := decodificador.Skip(); err != nil {
					return nil, erroDocumentoMalformado()
				}
			case ehElementoW(t.Name, "p"):
				if len(abertos) >= profundidadeMaximaParagrafos {
					return nil, erroDocumentoMalformado()
				}
				abertos = append(abertos, &strings.Builder{})
			case ehElementoW(t.Name, "t"):
				dentroDeTexto = true
			case ehElementoW(t.Name, "br") && len(abertos) > 0:
				_ = abertos[len(abertos)-1].WriteByte('\n') // strings.Builder nunca falha
			case ehElementoW(t.Name, "tab") && len(abertos) > 0 && len(t.Attr) == 0:
				_ = abertos[len(abertos)-1].WriteByte('\t')
			}
		case xml.EndElement:
			switch {
			case ehElementoW(t.Name, "t"):
				dentroDeTexto = false
			case ehElementoW(t.Name, "p") && len(abertos) > 0:
				if len(paragrafos) >= maximoParagrafos {
					return nil, erroDocumentoMalformado()
				}
				paragrafos = append(paragrafos, abertos[len(abertos)-1].String())
				abertos = abertos[:len(abertos)-1]
			}
		case xml.CharData:
			if dentroDeTexto && len(abertos) > 0 {
				_, _ = abertos[len(abertos)-1].Write(t)
			}
		}
	}
}
