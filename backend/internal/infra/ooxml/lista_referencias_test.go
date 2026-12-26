// RECORTE f4-lista-abnt-docx: ordem, destaque e parágrafo da lista de
// referências (C5 a C8). Todas as entradas são sintéticas.
package ooxml

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/daniel-halos/formatador/internal/domain/cdm"
	"github.com/daniel-halos/formatador/internal/domain/formatador"
	"github.com/daniel-halos/formatador/internal/domain/ruleset"
	"github.com/daniel-halos/formatador/internal/infra/errors"
	infraruleset "github.com/daniel-halos/formatador/internal/infra/ruleset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Fixtures e inspetores
// ---------------------------------------------------------------------------

const (
	souza   = "SOUZA, B. Solo. Revista, v. 1, 2020."
	almeida = "ALMEIDA, D. Clima. Revista, v. 2, 2021."
	brito   = "BRITO, C. Água. Revista, v. 3, 2019."

	// blocoApendice fica depois da última entrada: encerra marcadores abertos na
	// lista sem criar um segundo obstáculo.
	blocoApendice = `<w:p><w:r><w:t>APÊNDICE</w:t></w:r></w:p>`
)

func paragrafoLista(ppr, texto, sufixo string) string {
	return `<w:p>` + ppr + `<w:r><w:t>` + texto + `</w:t></w:r>` + sufixo + `</w:p>`
}

// corpoX1 é o corpo do critério X1: 0 título, 1 SOUZA, 2 vazio, 3 ALMEIDA,
// 4 BRITO, 5 APÊNDICE, w:sectPr.
var corpoX1 = paragrafoLista("", "REFERÊNCIAS", "") + paragrafoLista("", souza, "") + `<w:p/>` +
	paragrafoLista("", almeida, "") + paragrafoLista("", brito, "") + blocoApendice + sectPrDiferenteDoPlano

// trocarNoCorpo falha se o trecho não existir uma única vez: uma troca que não
// acontece deixaria o caso sem o obstáculo que ele diz provar.
func trocarNoCorpo(t *testing.T, corpo, de, para string) string {
	t.Helper()
	require.Equal(t, 1, strings.Count(corpo, de), "pré-condição: %q aparece uma vez", de)
	return strings.Replace(corpo, de, para, 1)
}

const relacoesLista = `<Relationships xmlns="` + namespaceOPC + `">` +
	`<Relationship Id="rStyles" Type="` + tipoRelacaoStyles + `" Target="styles.xml"/>` +
	`<Relationship Id="rId5" Type="` + namespaceRelacoes + `/image" Target="media/image1.png"/>` +
	`<Relationship Id="rId6" Type="` + namespaceRelacoes + `/footnotes" Target="footnotes.xml"/>` +
	`<Relationship Id="rId7" Type="` + namespaceRelacoes + `/comments" Target="comments.xml"/>` +
	`<Relationship Id="rId9" Type="` + namespaceRelacoes + `/hyperlink" Target="https://exemplo.org/solo" TargetMode="External"/></Relationships>`

// pacoteLista resolve toda referência usada pelos obstáculos (estilo, imagem,
// nota, comentário, endereço), para que o único defeito de um caso seja o que o
// nome dele diz.
func pacoteLista(t *testing.T, corpo, estilos string) []byte {
	t.Helper()
	partes := partesBaseDocx(alinhamentoFixture(corpo))
	const tipoParte = `ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.`
	partes[0].conteudo = []byte(trocarNoCorpo(t, string(partes[0].conteudo), "</Types>",
		`<Default Extension="png" ContentType="image/png"/><Override PartName="/word/styles.xml" `+tipoParte+`styles+xml"/>`+
			`<Override PartName="/word/footnotes.xml" `+tipoParte+`footnotes+xml"/><Override PartName="/word/comments.xml" `+tipoParte+`comments+xml"/></Types>`))
	return montarZip(t, append(partes,
		entradaZip{nome: "word/_rels/document.xml.rels", conteudo: []byte(relacoesLista)},
		entradaZip{nome: "word/styles.xml", conteudo: stylesXML(estilos)},
		entradaZip{nome: "word/footnotes.xml", conteudo: []byte(`<w:footnotes xmlns:w="` + espacoNomesW + `"><w:footnote w:id="2"><w:p/></w:footnote></w:footnotes>`)},
		entradaZip{nome: "word/comments.xml", conteudo: []byte(`<w:comments xmlns:w="` + espacoNomesW + `"><w:comment w:id="3" w:author="A"><w:p/></w:comment></w:comments>`)},
		entradaZip{nome: "word/media/image1.png", conteudo: []byte("\x89PNG\r\n\x1a\nsintetica")},
	))
}

func perfilV3(t *testing.T) ruleset.Definicao {
	t.Helper()
	conteudo, err := os.ReadFile(filepath.Join("..", "..", "..", "rulesets", "abnt-14724", "v3.yaml"))
	require.NoError(t, err)
	definicao, err := infraruleset.Carregar(conteudo)
	require.NoError(t, err)
	return definicao
}

var listaDoPerfil = ruleset.ListaReferencias{Alinhamento: "esquerda", EspacoEntrePT: 12}

// perfilV4 é o v3 mais a lista: a igualdade com o v4.yaml é o critério A1, em
// infra/ruleset.
func perfilV4(t *testing.T) ruleset.Definicao {
	t.Helper()
	definicao := perfilV3(t)
	lista := listaDoPerfil
	definicao.ListaReferencias = &lista
	return definicao
}

func planoDaLista(lista formatador.ListaReferencias) formatador.Plano {
	lista.Perfil, lista.Entrelinha = listaDoPerfil, 1
	return formatador.Plano{Pagina: paginaSintetica(), Corpo: corpoSilente(), ListaReferencias: &lista}
}

func planoConfirmado(entradas ...int) formatador.Plano {
	return planoDaLista(formatador.ListaReferencias{Entradas: entradas, Ordenar: true})
}

// planoDoPacote percorre análise e Planejar, com os papéis de confirmados
// gravados como o PATCH do dono grava.
func planoDoPacote(t *testing.T, pacote []byte, definicao ruleset.Definicao, confirmados map[int]cdm.Papel) formatador.Plano {
	t.Helper()
	blocos, err := AnalisarEstrutura(pacote)
	require.NoError(t, err)
	for ordinal, papel := range confirmados {
		blocos[ordinal], err = blocos[ordinal].Reclassificar(papel, 1, cdm.OrigemUsuario)
		require.NoError(t, err)
	}
	plano, err := formatador.Planejar(cdm.NovoIndice(blocos), definicao)
	require.NoError(t, err)
	return plano
}

var indiceF1 = map[int]cdm.Papel{0: cdm.Secao(1), 1: cdm.Referencia, 3: cdm.Referencia, 4: cdm.Referencia, 5: cdm.Secao(1)}

func aplicarLista(t *testing.T, pacote []byte, plano formatador.Plano) (saida, documentoXML []byte) {
	t.Helper()
	doc := abrirParaSubstituicao(t, pacote)
	require.NoError(t, doc.AplicarPlano(plano, MargensComplementares{}))
	saida = salvarSubstituicao(t, doc)
	return saida, lerParte(t, saida, "word/document.xml")
}

// textosDoCorpo devolve o texto de cada bloco, pela mesma leitura que numera os
// ordinais.
func textosDoCorpo(t *testing.T, pacote []byte) []string {
	t.Helper()
	blocos, err := abrirParaSubstituicao(t, pacote).ExtrairBlocos()
	require.NoError(t, err)
	textos := make([]string, len(blocos))
	for i, bloco := range blocos {
		textos[i] = bloco.Texto
	}
	return textos
}

var ordemX1 = []string{"REFERÊNCIAS", almeida, "", brito, souza, "APÊNDICE"}

func paragrafoDoCorpo(t *testing.T, documentoXML []byte, ordinal int) *noXMLPagina {
	t.Helper()
	corpo, err := corpoXMLParagrafos(documentoXML)
	require.NoError(t, err)
	for _, filho := range corpo.filhos {
		if _, bloco := tipoDoElemento(filho.nome); bloco {
			if ordinal == 0 {
				return filho
			}
			ordinal--
		}
	}
	require.Fail(t, "ordinal fora do corpo")
	return nil
}

// conteudoSemPPr devolve os bytes do parágrafo depois do w:pPr.
func conteudoSemPPr(t *testing.T, documentoXML []byte, ordinal int) string {
	t.Helper()
	paragrafo := paragrafoDoCorpo(t, documentoXML, ordinal)
	inicio := paragrafo.fim
	if pprs := filhosW(paragrafo, "pPr"); len(pprs) == 1 {
		inicio = pprs[0].fechoFim
	}
	return string(documentoXML[inicio:paragrafo.fechoInicio])
}

type runLista struct{ rpr, texto string }

// runsDiretos devolve, por w:r filho direto do parágrafo, o XML dentro do w:rPr
// e o texto decodificado.
func runsDiretos(t *testing.T, documentoXML []byte, ordinal int) []runLista {
	t.Helper()
	var runs []runLista
	for _, run := range filhosW(paragrafoDoCorpo(t, documentoXML, ordinal), "r") {
		lido := runLista{texto: strings.Join(extrairTextosWT(t, documentoXML[run.inicio:run.fechoFim]), "")}
		for _, rpr := range filhosW(run, "rPr") {
			lido.rpr += string(documentoXML[rpr.fim:rpr.fechoInicio])
		}
		runs = append(runs, lido)
	}
	return runs
}

func negritos(t *testing.T, documentoXML []byte, ordinal int) []string {
	t.Helper()
	var textos []string
	for _, run := range runsDiretos(t, documentoXML, ordinal) {
		if strings.Contains(run.rpr, `<w:b w:val="1"/>`) {
			textos = append(textos, run.texto)
		}
	}
	return textos
}

func alinhamentoDoOrdinal(t *testing.T, documentoXML []byte, ordinal int) string {
	t.Helper()
	return unicaPropriedade(t, propriedadesDoParagrafo(t, documentoXML, ordinal), "jc")["val"]
}

// conferirPropriedadesF1 confere as propriedades de C7 em um ordinal.
func conferirPropriedadesF1(t *testing.T, documentoXML []byte, ordinal int, depois string) {
	t.Helper()
	propriedades := propriedadesDoParagrafo(t, documentoXML, ordinal)
	assert.Equal(t, map[string]string{"val": "left"}, unicaPropriedade(t, propriedades, "jc"), "jc no ordinal %d", ordinal)
	assert.Equal(t, map[string]string{"val": "0"}, unicaPropriedade(t, propriedades, "contextualSpacing"), "contextualSpacing no ordinal %d", ordinal)
	assert.Equal(t, map[string]string{"line": "240", "lineRule": "auto", "before": "0", "beforeAutospacing": "0", "after": depois, "afterAutospacing": "0"},
		unicaPropriedade(t, propriedades, "spacing"), "spacing no ordinal %d", ordinal)
}

// ---------------------------------------------------------------------------
// X1 a X3 — reordenação
// ---------------------------------------------------------------------------

func TestListaReferenciasReordena(t *testing.T) {
	t.Run("X1", func(t *testing.T) {
		saida, documentoXML := aplicarLista(t, docxSintetico(t, alinhamentoFixture(corpoX1)), planoConfirmado(1, 3, 4))
		assert.Equal(t, ordemX1, textosDoCorpo(t, saida))
		corpo, err := corpoXMLParagrafos(documentoXML)
		require.NoError(t, err)
		assert.Equal(t, "sectPr", corpo.filhos[len(corpo.filhos)-1].nome.Local)
	})
	t.Run("X1/plano sem Ordenar", func(t *testing.T) {
		pacote := docxSintetico(t, alinhamentoFixture(corpoX1))
		plano := planoConfirmado(1, 3, 4)
		plano.ListaReferencias.Ordenar = false
		saida, documentoXML := aplicarLista(t, pacote, plano)
		assert.Equal(t, textosDoCorpo(t, pacote), textosDoCorpo(t, saida))
		assert.Equal(t, "left", alinhamentoDoOrdinal(t, documentoXML, 1))
	})
}

func TestListaReferenciasObstaculos(t *testing.T) {
	const namespaceMath = "http://schemas.openxmlformats.org/officeDocument/2006/math"
	const (
		revisao   = ` w:id="90" w:author="A" w:date="2020-01-01T00:00:00Z"`
		desenho   = `<w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"><wp:extent cx="1" cy="1"/><wp:docPr id="1" name="i"/><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"/></a:graphic></wp:inline></w:drawing></w:r>`
		campo     = `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
		nota      = `<w:r><w:footnoteReference w:id="2"/></w:r>`
		numeracao = `<w:pPr><w:numPr><w:numId w:val="1"/></w:numPr></w:pPr>`
		comEstilo = `<w:pPr><w:pStyle w:val="Entrada"/></w:pPr>`
	)
	link := func(conteudo string) string {
		return `<w:hyperlink xmlns:r="` + namespaceRelacoes + `" r:id="rId9">` + conteudo + `</w:hyperlink>`
	}
	noRPr := func(conteudo string) string { return `<w:r><w:rPr>` + conteudo + `</w:rPr><w:tab/></w:r>` }
	estilo := func(id, atributos, conteudo string) string {
		return `<w:style w:type="paragraph" w:styleId="` + id + `"` + atributos + `>` + conteudo + `</w:style>`
	}
	const base, numPrDoEstilo = `<w:basedOn w:val="Base"/>`, `<w:pPr><w:numPr><w:numId w:val="1"/></w:numPr></w:pPr>`
	cadeia := func(niveis int) string {
		var estilos strings.Builder
		id := "Entrada"
		for i := range niveis - 1 {
			proximo := fmt.Sprintf("N%d", i)
			estilos.WriteString(estilo(id, "", `<w:basedOn w:val="`+proximo+`"/>`))
			id = proximo
		}
		return estilos.String() + estilo(id, "", "")
	}

	// conferir aplica a lista confirmada. Obstáculo nunca vira erro e nunca
	// impede C7; sem obstáculo, a mesma fixture reordena.
	conferir := func(t *testing.T, corpo, estilos string, entradas []int, reordena bool) []byte {
		t.Helper()
		pacote := pacoteLista(t, corpo, estilos)
		saida, documentoXML := aplicarLista(t, pacote, planoConfirmado(entradas...))
		antes, depois := textosDoCorpo(t, pacote), textosDoCorpo(t, saida)
		if reordena {
			assert.NotEqual(t, antes, depois, "o controle precisa reordenar")
			assert.Contains(t, depois[1], almeida)
			slices.Sort(antes)
			slices.Sort(depois)
		}
		assert.Equal(t, antes, depois)
		for _, ordinal := range entradas {
			assert.Equal(t, "left", alinhamentoDoOrdinal(t, documentoXML, ordinal), "ordinal %d", ordinal)
		}
		return documentoXML
	}

	const (
		reordena    = iota // controle: a mesma construção, sem o que dá nome ao caso
		propriedade        // impede mover, não impede o destaque (C6)
		conteudo           // impede mover e destacar
	)
	for _, caso := range []struct {
		nome                        string
		ppr, sufixo, fecho, estilos string
		efeito                      int
	}{
		{"controle", "", "", "", "", reordena},
		{"controle com estilos sem numPr", comEstilo, "", "", estilo("Entrada", "", base) + estilo("Base", "", "") + estilo("Padrao", ` w:default="1"`, ""), reordena},
		{"controle com cadeia de 32 estilos", comEstilo, "", "", cadeia(32), reordena},
		{"controle com parada de tabulação", `<w:pPr><w:tabs><w:tab w:val="left" w:pos="709"/></w:tabs></w:pPr>`, "", "", "", reordena},
		{"controle com hyperlink de runs", "", link(`<w:r><w:tab/></w:r>`), "", "", reordena},
		{"controle com marcador pareado", "", `<w:bookmarkStart w:id="8" w:name="m"/><w:bookmarkEnd w:id="8"/>`, "", "", reordena},
		{"controle com rPr de parágrafo", `<w:pPr><w:rPr><w:i/></w:rPr></w:pPr>`, "", "", "", reordena},

		{"numPr direto", numeracao, "", "", "", propriedade},
		{"numPr herdado", comEstilo, "", "", estilo("Entrada", "", base) + estilo("Base", "", numPrDoEstilo), propriedade},
		{"numPr no estilo padrão", "", "", "", estilo("Padrao", ` w:default="1"`, numPrDoEstilo), propriedade},
		{"pStyle ausente de styles", comEstilo, "", "", estilo("Outro", "", ""), propriedade},
		{"ciclo em basedOn", comEstilo, "", "", estilo("Entrada", "", base) + estilo("Base", "", `<w:basedOn w:val="Entrada"/>`), propriedade},
		{"estilo que não é de parágrafo", comEstilo, "", "", `<w:style w:type="character" w:styleId="Entrada"/>`, propriedade},
		{"cadeia de 33 estilos", comEstilo, "", "", cadeia(33), propriedade},
		{"styleId repetido", comEstilo, "", "", estilo("Entrada", "", "") + estilo("Entrada", "", numPrDoEstilo), propriedade},
		{"basedOn sem val", comEstilo, "", "", estilo("Entrada", "", `<w:basedOn/>`), propriedade},
		{"pStyle sem val", `<w:pPr><w:pStyle/></w:pPr>`, "", "", "", propriedade},
		{"dois estilos padrão", "", "", "", estilo("P1", ` w:default="1"`, "") + estilo("P2", ` w:default="1"`, ""), propriedade},
		{"sectPr em pPr", `<w:pPr><w:sectPr/></w:pPr>`, "", "", "", propriedade},
		{"framePr", `<w:pPr><w:framePr w:w="100"/></w:pPr>`, "", "", "", propriedade},
		{"specVanish na marca do parágrafo", `<w:pPr><w:rPr><w:specVanish/></w:rPr></w:pPr>`, "", "", "", propriedade},
		{"pageBreakBefore", `<w:pPr><w:pageBreakBefore/></w:pPr>`, "", "", "", propriedade},
		{"pPrChange", `<w:pPr><w:pPrChange` + revisao + `><w:pPr/></w:pPrChange></w:pPr>`, "", "", "", propriedade},
		{"ins em pPr/rPr", `<w:pPr><w:rPr><w:ins` + revisao + `/></w:rPr></w:pPr>`, "", "", "", propriedade},
		{"del em pPr/rPr", `<w:pPr><w:rPr><w:del` + revisao + `/></w:rPr></w:pPr>`, "", "", "", propriedade},
		{"moveFrom em pPr/rPr", `<w:pPr><w:rPr><w:moveFrom` + revisao + `/></w:rPr></w:pPr>`, "", "", "", propriedade},
		{"moveTo em pPr/rPr", `<w:pPr><w:rPr><w:moveTo` + revisao + `/></w:rPr></w:pPr>`, "", "", "", propriedade},
		{"rPrChange em pPr/rPr", `<w:pPr><w:rPr><w:rPrChange` + revisao + `><w:rPr/></w:rPrChange></w:rPr></w:pPr>`, "", "", "", propriedade},
		{"rPrChange em run", "", noRPr(`<w:rPrChange` + revisao + `><w:rPr/></w:rPrChange>`), "", "", propriedade},

		{"w:ins", "", `<w:ins` + revisao + `><w:r><w:tab/></w:r></w:ins>`, "", "", conteudo},
		{"w:del", "", `<w:del` + revisao + `><w:r><w:delText>x</w:delText></w:r></w:del>`, "", "", conteudo},
		{"w:moveFrom", "", `<w:moveFrom` + revisao + `><w:r><w:tab/></w:r></w:moveFrom>`, "", "", conteudo},
		{"w:moveTo", "", `<w:moveTo` + revisao + `><w:r><w:tab/></w:r></w:moveTo>`, "", "", conteudo},
		{"w:fldSimple", "", `<w:fldSimple w:instr=" PAGE "><w:r><w:tab/></w:r></w:fldSimple>`, "", "", conteudo},
		{"w:fldChar", "", campo, "", "", conteudo},
		{"commentRangeStart", "", `<w:commentRangeStart w:id="3"/>`, `<w:commentRangeEnd w:id="3"/><w:r><w:commentReference w:id="3"/></w:r>`, "", conteudo},
		{"footnoteReference", "", nota, "", "", conteudo},
		{"br type=page", "", `<w:r><w:br w:type="page"/></w:r>`, "", "", conteudo},
		{"br type=column", "", `<w:r><w:br w:type="column"/></w:r>`, "", "", conteudo},
		{"hyperlink com filho que não é run", "", link(`<w:proofErr w:type="spellStart"/>`), "", "", conteudo},
		{"hyperlink com fldChar", "", link(campo), "", "", conteudo},
		{"hyperlink com footnoteReference", "", link(nota), "", "", conteudo},
		{"w:drawing", "", desenho, "", "", conteudo},
		{"marcador sem id", "", `<w:bookmarkStart w:name="m"/><w:bookmarkEnd/>`, "", "", conteudo},
		{"marcador aberto duas vezes", "", `<w:bookmarkStart w:id="8" w:name="m"/><w:bookmarkStart w:id="8" w:name="n"/><w:bookmarkEnd w:id="8"/>`, "", "", conteudo},
		{"run de outro namespace", "", `<m:r xmlns:m="` + namespaceMath + `"/>`, "", "", conteudo},
		{"texto de outro namespace no run", "", `<w:r><m:t xmlns:m="` + namespaceMath + `">x</m:t></w:r>`, "", "", conteudo},
		{"mc:AlternateContent", "", `<w:r><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="w14" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"><w:noBreakHyphen/></mc:Choice><mc:Fallback><w:softHyphen/></mc:Fallback></mc:AlternateContent></w:r>`, "", "", conteudo},
	} {
		// Uma entrada por vez: guarda que esqueça a primeira ou a última falha.
		for ordinal, texto := range map[int]string{1: souza, 3: almeida, 4: brito} {
			t.Run("X2/"+caso.nome+"/"+strings.SplitN(texto, ",", 2)[0], func(t *testing.T) {
				corpo := corpoX1
				if caso.ppr+caso.sufixo != "" {
					corpo = trocarNoCorpo(t, corpo, paragrafoLista("", texto, ""), paragrafoLista(caso.ppr, texto, caso.sufixo))
				}
				if caso.fecho != "" {
					corpo = trocarNoCorpo(t, corpo, blocoApendice, strings.Replace(blocoApendice, `</w:p>`, caso.fecho+`</w:p>`, 1))
				}
				documentoXML := conferir(t, corpo, caso.estilos, []int{1, 3, 4}, caso.efeito == reordena)
				if caso.efeito == conteudo {
					assert.Empty(t, negritos(t, documentoXML, ordinal), "conteúdo não suportado fica sem destaque")
				} else {
					assert.Equal(t, []string{"Revista"}, negritos(t, documentoXML, ordinal))
				}
			})
		}
	}

	vazio := func(conteudo string) string { return `<w:p>` + conteudo + `</w:p>` }
	const seguinte = `<w:p><w:r><w:t>` + brito
	fechoMarcador := strings.Replace(blocoApendice, `<w:p>`, `<w:p><w:bookmarkEnd w:id="8"/>`, 1)
	for _, caso := range []struct {
		nome     string
		trocas   [][2]string
		entradas []int
		reordena bool
	}{
		{"controle com parágrafo só de espaços", [][2]string{{`<w:p/>`, vazio(`<w:r><w:t xml:space="preserve">  </w:t></w:r>`)}}, []int{1, 3, 4}, true},
		{"marcador entre duas entradas", [][2]string{
			{souza + `</w:t></w:r>`, souza + `</w:t></w:r><w:bookmarkStart w:id="8" w:name="m"/>`},
			{almeida + `</w:t></w:r>`, almeida + `</w:t></w:r><w:bookmarkEnd w:id="8"/>`}}, []int{1, 3, 4}, false},
		{"bookmarkEnd de marcador aberto antes da lista", [][2]string{
			{`REFERÊNCIAS</w:t></w:r>`, `REFERÊNCIAS</w:t></w:r><w:bookmarkStart w:id="8" w:name="m"/>`},
			{almeida + `</w:t></w:r>`, almeida + `</w:t></w:r><w:bookmarkEnd w:id="8"/>`}}, []int{1, 3, 4}, false},
		{"sectPr no parágrafo vazio", [][2]string{{`<w:p/>`, vazio(`<w:pPr><w:sectPr/></w:pPr>`)}}, []int{1, 3, 4}, false},
		{"estilo não resolvido no parágrafo vazio", [][2]string{{`<w:p/>`, vazio(comEstilo)}}, []int{1, 3, 4}, false},
		{"w:drawing no parágrafo vazio", [][2]string{{`<w:p/>`, vazio(desenho)}}, []int{1, 3, 4}, false},
		{"bookmarkStart sem par no parágrafo vazio", [][2]string{{`<w:p/>`, vazio(`<w:bookmarkStart w:id="8" w:name="m"/>`)}, {blocoApendice, fechoMarcador}}, []int{1, 3, 4}, false},
		{"w:tbl entre entradas", [][2]string{{seguinte, `<w:tbl><w:tr><w:tc><w:p/></w:tc></w:tr></w:tbl>` + seguinte}}, []int{1, 3, 5}, false},
		{"w:sdt entre entradas", [][2]string{{seguinte, `<w:sdt><w:sdtContent><w:p/></w:sdtContent></w:sdt>` + seguinte}}, []int{1, 3, 4}, false},
		{"bookmarkStart no corpo", [][2]string{{seguinte, `<w:bookmarkStart w:id="8" w:name="m"/>` + seguinte}, {blocoApendice, fechoMarcador}}, []int{1, 3, 4}, false},
		{"texto que não é entrada", [][2]string{{seguinte, paragrafoLista("", "Nota da autora.", "") + seguinte}}, []int{1, 3, 5}, false},
		{"entrada que Ordenar não reconhece", [][2]string{{almeida, "[1] " + almeida}}, []int{1, 3, 4}, false},
	} {
		t.Run("X2/"+caso.nome, func(t *testing.T) {
			corpo := corpoX1
			for _, troca := range caso.trocas {
				corpo = trocarNoCorpo(t, corpo, troca[0], troca[1])
			}
			documentoXML := conferir(t, corpo, "", caso.entradas, caso.reordena)
			if caso.reordena {
				conferirPropriedadesF1(t, documentoXML, 1, "0")
			}
		})
	}

	t.Run("X2/controle com estilo próprio e padrão duvidoso", func(t *testing.T) {
		corpo := trocarNoCorpo(t, corpoX1, `<w:p/>`, vazio(comEstilo))
		for _, texto := range []string{souza, almeida, brito} {
			corpo = trocarNoCorpo(t, corpo, paragrafoLista("", texto, ""), paragrafoLista(comEstilo, texto, ""))
		}
		conferir(t, corpo, estilo("Entrada", "", "")+estilo("P1", ` w:default="1"`, "")+estilo("P2", ` w:default="1"`, ""), []int{1, 3, 4}, true)
	})
	t.Run("X2/styles sem relacionamento", func(t *testing.T) {
		pacote := docxComRelacoesStyles(t, alinhamentoFixture(corpoX1), nil, stylesXML(""))
		saida, documentoXML := aplicarLista(t, pacote, planoConfirmado(1, 3, 4))
		assert.Equal(t, textosDoCorpo(t, pacote), textosDoCorpo(t, saida))
		assert.Equal(t, "left", alinhamentoDoOrdinal(t, documentoXML, 1))
	})
}

const (
	marcadorX3 = `<w:bookmarkStart w:id="7" w:name="ref1"/>`
	fimX3      = `<w:bookmarkEnd w:id="7"/><w:hyperlink xmlns:r="` + namespaceRelacoes + `" r:id="rId9"><w:r><w:t>https://exemplo.org/solo</w:t></w:r></w:hyperlink>`
)

// corpoX3 troca SOUZA por uma entrada com tudo o que a lista branca aceita. O
// separador fica entre a autoria e o título: lido como nada, a entrada deixaria
// de ser reconhecida.
func corpoX3(t *testing.T, separador string) string {
	t.Helper()
	return trocarNoCorpo(t, corpoX1, paragrafoLista("", souza, ""),
		`<w:p><w:pPr><w:ind w:left="709" w:hanging="709"/></w:pPr>`+marcadorX3+
			`<w:r><w:t>SOUZA, B.</w:t></w:r><w:r>`+separador+`</w:r><w:proofErr w:type="spellStart"/>`+
			`<w:r><w:lastRenderedPageBreak/><w:t xml:space="preserve">Solo. Revista, v. 1, 2020. Disponível em: </w:t></w:r><w:proofErr w:type="spellEnd"/>`+
			fimX3+`</w:p>`)
}

func TestListaReferenciasMoveParagrafoInteiro(t *testing.T) {
	for nome, separador := range map[string]string{
		"tab": `<w:tab/>`, "br": `<w:br/>`, "br textWrapping": `<w:br w:type="textWrapping"/>`, "cr": `<w:cr/>`,
	} {
		t.Run("X3/"+nome, func(t *testing.T) {
			saida, documentoXML := aplicarLista(t, pacoteLista(t, corpoX3(t, separador), ""), planoConfirmado(1, 3, 4))
			textos := textosDoCorpo(t, saida)
			assert.Equal(t, ordemX1[:4], textos[:4])
			assert.Equal(t, "SOUZA, B.Solo. Revista, v. 1, 2020. Disponível em: https://exemplo.org/solo", textos[4])
			ultimo := xmlDosBlocosDeTopo(t, documentoXML)[4]
			assert.Contains(t, ultimo, marcadorX3)
			assert.Contains(t, ultimo, fimX3)
			assert.Contains(t, ultimo, `<w:r>`+separador+`</w:r><w:proofErr w:type="spellStart"/>`)
			assert.Contains(t, ultimo, `<w:r><w:lastRenderedPageBreak/><w:t xml:space="preserve">Solo. </w:t></w:r>`)
			assert.Equal(t, map[string]string{"left": "709", "hanging": "709"},
				unicaPropriedade(t, propriedadesDoParagrafo(t, documentoXML, 4), "ind"))
			assert.Equal(t, []string{"Revista"}, negritos(t, documentoXML, 4))
		})
	}
}

// ---------------------------------------------------------------------------
// H1 a H6 — destaque
// ---------------------------------------------------------------------------

func TestListaReferenciasDestaca(t *testing.T) {
	const h1 = `<w:r><w:t>SILVA, A. Solo urbano: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`
	aplicar := func(t *testing.T, entradas ...string) []byte {
		t.Helper()
		ordinais := make([]int, len(entradas))
		for i := range entradas {
			ordinais[i] = i
		}
		corpo := `<w:p>` + strings.Join(entradas, `</w:p><w:p>`) + `</w:p>` + sectPrDiferenteDoPlano
		_, documentoXML := aplicarLista(t, pacoteLista(t, corpo, ""), planoConfirmado(ordinais...))
		return documentoXML
	}

	t.Run("H1", func(t *testing.T) {
		assert.Equal(t, `<w:r><w:t xml:space="preserve">SILVA, A. </w:t></w:r>`+
			`<w:r><w:rPr><w:b w:val="1"/></w:rPr><w:t xml:space="preserve">Solo urbano</w:t></w:r>`+
			`<w:r><w:t xml:space="preserve">: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`,
			conteudoSemPPr(t, aplicar(t, h1), 0))
	})
	t.Run("H2", func(t *testing.T) {
		documentoXML := aplicar(t, `<w:r><w:rPr><w:i/></w:rPr><w:t xml:space="preserve">SILVA, A. Solo </w:t></w:r>`+
			`<w:r><w:rPr><w:b w:val="0"/></w:rPr><w:t>urbano: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`)
		assert.Equal(t, []runLista{
			{`<w:i/>`, "SILVA, A. "},
			{`<w:b w:val="1"/><w:i/>`, "Solo "},
			{`<w:b w:val="1"/>`, "urbano"},
			{`<w:b w:val="0"/>`, ": teoria. São Paulo: Atlas, 2010."},
		}, runsDiretos(t, documentoXML, 0))
	})
	t.Run("H1/xml:space com outro prefixo", func(t *testing.T) {
		documentoXML := aplicar(t, `<w:r><w:t xmlns:x="http://www.w3.org/XML/1998/namespace" x:space="preserve">SILVA, A. Solo urbano: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`)
		assert.Equal(t, []string{"Solo urbano"}, negritos(t, documentoXML, 0))
	})
	t.Run("H1/prefixo alternativo", func(t *testing.T) {
		trocar := strings.NewReplacer(`w:`, `q:`, `xmlns:w=`, `xmlns:q=`).Replace
		_, documentoXML := aplicarLista(t, docxSintetico(t, []byte(trocar(string(alinhamentoFixture(`<w:p>`+h1+`</w:p>`))))), planoConfirmado(0))
		assert.Equal(t, trocar(`<w:r><w:t xml:space="preserve">SILVA, A. </w:t></w:r>`+
			`<w:r><w:rPr><w:b w:val="1"/></w:rPr><w:t xml:space="preserve">Solo urbano</w:t></w:r>`+
			`<w:r><w:t xml:space="preserve">: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`), conteudoSemPPr(t, documentoXML, 0))
	})
	t.Run("H2/quebra renderizada depois do trecho", func(t *testing.T) {
		cru := conteudoSemPPr(t, aplicar(t, strings.Replace(h1, ` São Paulo`, `</w:t><w:lastRenderedPageBreak/><w:t xml:space="preserve"> São Paulo`, 1)), 0)
		assert.Contains(t, cru, `: teoria.</w:t><w:lastRenderedPageBreak/><w:t xml:space="preserve"> São Paulo: Atlas, 2010.</w:t></w:r>`)
	})
	t.Run("H2/tag de abertura do run", func(t *testing.T) {
		cru := conteudoSemPPr(t, aplicar(t, strings.Replace(h1, `<w:r>`, `<w:r w:rsidR="00AB12CD">`, 1)), 0)
		assert.Equal(t, 3, strings.Count(cru, `<w:r w:rsidR="00AB12CD">`))
	})
	t.Run("H3", func(t *testing.T) {
		documentoXML := aplicar(t, `<w:r><w:t>SILVA, A. Solo &amp; água: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`)
		cru := conteudoSemPPr(t, documentoXML, 0)
		assert.Contains(t, cru, `<w:rPr><w:b w:val="1"/></w:rPr><w:t xml:space="preserve">Solo &amp; água</w:t>`)
		assert.Equal(t, 1, strings.Count(cru, "&amp;"))
		assert.Equal(t, "SILVA, A. Solo & água: teoria. São Paulo: Atlas, 2010.", strings.Join(extrairTextosWT(t, documentoXML), ""))
	})

	const inicio, resto = `<w:r><w:t xml:space="preserve">ALMEIDA, A. </w:t></w:r>`, `<w:r><w:t>: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`
	const titulo = `<w:r><w:t>Solo urbano</w:t></w:r>`
	for nome, trecho := range map[string]string{
		"H4/hyperlink":                    `<w:hyperlink xmlns:r="` + namespaceRelacoes + `" r:id="rId9">` + titulo + `</w:hyperlink>`,
		"H4/w:b sem namespace":            `<w:r><w:rPr><w:b val="0"/></w:rPr><w:t>Solo urbano</w:t></w:r>`,
		"H4/w14:glow em parte do título":  `<w:r><w:t xml:space="preserve">Solo </w:t></w:r><w:r><w:rPr><w14:glow xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" w14:rad="63500"/></w:rPr><w:t>urbano</w:t></w:r>`,
		"H4/hyperlink em parte do título": `<w:r><w:t xml:space="preserve">Solo </w:t></w:r><w:hyperlink xmlns:r="` + namespaceRelacoes + `" r:id="rId9"><w:r><w:t>urbano</w:t></w:r></w:hyperlink>`,
		"H4/ins":                          `<w:ins w:id="90" w:author="A" w:date="2020-01-01T00:00:00Z">` + titulo + `</w:ins>`,
		"H4/w14:glow":                     `<w:r><w:rPr><w14:glow xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" w14:rad="63500"/></w:rPr><w:t>Solo urbano</w:t></w:r>`,
	} {
		t.Run(nome, func(t *testing.T) {
			primeira := inicio + trecho + resto
			documentoXML := aplicar(t, primeira, `<w:r><w:t>`+brito+`</w:t></w:r>`)
			assert.Equal(t, primeira, conteudoSemPPr(t, documentoXML, 0))
			assert.Equal(t, []string{"Revista"}, negritos(t, documentoXML, 1))
		})
	}
	t.Run("H4/controle", func(t *testing.T) {
		documentoXML := aplicar(t, inicio+titulo+resto, `<w:r><w:t>`+brito+`</w:t></w:r>`)
		assert.Equal(t, inicio+`<w:r><w:rPr><w:b w:val="1"/></w:rPr><w:t>Solo urbano</w:t></w:r>`+resto, conteudoSemPPr(t, documentoXML, 0),
			"w:t não cortado conserva os bytes")
	})

	t.Run("H5", func(t *testing.T) {
		documentoXML := aplicar(t, `<w:r><w:t xml:space="preserve">SILVA, A. </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>Um estudo</w:t></w:r>`+
			`<w:r><w:t xml:space="preserve"> de </w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>Escherichia</w:t></w:r><w:r><w:t>. Revista, v. 1, 2020.</w:t></w:r>`)
		assert.Equal(t, []runLista{
			{"", "SILVA, A. "}, {`<w:b/>`, "Um estudo"}, {"", " de "}, {`<w:i/>`, "Escherichia"},
			{"", ". "}, {`<w:b w:val="1"/>`, "Revista"}, {"", ", v. 1, 2020."},
		}, runsDiretos(t, documentoXML, 0))
	})

	for nome, run := range map[string]string{
		"H6/comentário":            strings.Replace(h1, "Solo urbano", "Solo <!--c-->urbano", 1),
		"H6/CDATA":                 `<w:r><w:t><![CDATA[SILVA, A. Solo urbano: teoria. São Paulo: Atlas, 2010.]]></w:t></w:r>`,
		"H6/instrução":             strings.Replace(h1, "Solo urbano", "Solo <?x y?>urbano", 1),
		"H6/texto solto entre w:t": `<w:r><w:t xml:space="preserve">SILVA, A. Solo urbano: teoria. </w:t>solto<w:t>São Paulo: Atlas, 2010.</w:t></w:r>`,
		"H6/texto solto depois":    strings.Replace(h1, `</w:t>`, `</w:t>solto`, 1),
		"H6/texto solto no começo": strings.Replace(h1, `<w:t>`, `solto<w:t>`, 1),
	} {
		t.Run(nome, func(t *testing.T) {
			documentoXML := aplicar(t, run)
			assert.Equal(t, run, conteudoSemPPr(t, documentoXML, 0))
			assert.Equal(t, "left", alinhamentoDoOrdinal(t, documentoXML, 0), "a entrada recebe o parágrafo mesmo sem destaque")
		})
	}
	t.Run("H6/comentário em run que não é cortado", func(t *testing.T) {
		const comentado = `<w:t>Solo <!--c-->urbano</w:t></w:r>`
		documentoXML := aplicar(t, `<w:r><w:t xml:space="preserve">SILVA, A. </w:t></w:r><w:r>`+comentado+resto)
		assert.Equal(t, []string{"Solo urbano"}, negritos(t, documentoXML, 0))
		assert.Contains(t, conteudoSemPPr(t, documentoXML, 0), `<w:rPr><w:b w:val="1"/></w:rPr>`+comentado)
	})
	t.Run("H6/atributo space de outro prefixo", func(t *testing.T) {
		documentoXML := aplicar(t, `<w:r><w:t xmlns:q="urn:q" q:space="a">SILVA, A. Solo urbano: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`)
		assert.Contains(t, conteudoSemPPr(t, documentoXML, 0), `<w:t xmlns:q="urn:q" q:space="a" xml:space="preserve">SILVA, A. </w:t>`)
	})
	t.Run("H1/parada de tabulação não conta como texto", func(t *testing.T) {
		corpo := paragrafoLista(`<w:pPr><w:tabs><w:tab w:val="left" w:pos="709"/></w:tabs></w:pPr>`, "SILVA, A. Solo urbano: teoria. São Paulo: Atlas, 2010.", "")
		_, documentoXML := aplicarLista(t, pacoteLista(t, corpo+sectPrDiferenteDoPlano, ""), planoConfirmado(0))
		assert.Equal(t, []string{"Solo urbano"}, negritos(t, documentoXML, 0))
	})
	t.Run("H6/w:t inteiro em run cortado", func(t *testing.T) {
		const autor = `<w:t xml:space='preserve'>SILVA, &#193;. </w:t>`
		documentoXML := aplicar(t, `<w:r>`+autor+`<w:t>Solo urbano: teoria. São Paulo: Atlas, 2010.</w:t></w:r>`)
		assert.Equal(t, []string{"Solo urbano"}, negritos(t, documentoXML, 0))
		assert.Contains(t, conteudoSemPPr(t, documentoXML, 0), `<w:r>`+autor+`</w:r>`, "w:t não cortado conserva os bytes")
	})
	t.Run("H6/referência numérica no autor", func(t *testing.T) {
		documentoXML := aplicar(t, strings.Replace(h1, "SILVA, A.", "SILVA, &#193;.", 1))
		assert.Equal(t, []string{"Solo urbano"}, negritos(t, documentoXML, 0))
		assert.Equal(t, "SILVA, Á. Solo urbano: teoria. São Paulo: Atlas, 2010.", strings.Join(extrairTextosWT(t, documentoXML), ""))
	})
}

// ---------------------------------------------------------------------------
// F1, F2 e I1 a I4 — parágrafo e integração
// ---------------------------------------------------------------------------

func TestListaReferenciasParagrafo(t *testing.T) {
	t.Run("F1", func(t *testing.T) {
		pacote := pacoteLista(t, corpoX1, "")
		saida, documentoXML := aplicarLista(t, pacote, planoDoPacote(t, pacote, perfilV4(t), indiceF1))
		assert.Equal(t, ordemX1, textosDoCorpo(t, saida))
		conferirPropriedadesF1(t, documentoXML, 1, "0")
		conferirPropriedadesF1(t, documentoXML, 3, "240")
		conferirPropriedadesF1(t, documentoXML, 4, "240")
	})
	t.Run("F2", func(t *testing.T) {
		corpo := paragrafoLista(`<w:pPr><w:spacing w:before="120" w:beforeAutospacing="1" w:after="600" w:afterAutospacing="1"/><w:contextualSpacing/><w:jc w:val="both"/></w:pPr>`, almeida, "") +
			paragrafoLista("", brito, "") + sectPrDiferenteDoPlano
		_, documentoXML := aplicarLista(t, pacoteLista(t, corpo, ""), planoConfirmado(0, 1))
		conferirPropriedadesF1(t, documentoXML, 0, "240")
	})
	t.Run("F2/pPr fora de ordem", func(t *testing.T) {
		corpo := paragrafoLista(`<w:pPr><w:jc w:val="both"/><w:spacing w:after="10"/></w:pPr>`, almeida, "") + sectPrDiferenteDoPlano
		_, documentoXML := aplicarLista(t, pacoteLista(t, corpo, ""), planoConfirmado(0))
		conferirPropriedadesF1(t, documentoXML, 0, "240")
	})
	for nome, caso := range map[string]struct{ seguinte, depois string }{
		"F2/última entrada antes de parágrafo vazio final": {`<w:p/>`, "0"},
		"F2/w:sdt entre a entrada e o vazio":               {`<w:sdt><w:sdtContent><w:p><w:r><w:t>nota</w:t></w:r></w:p></w:sdtContent></w:sdt><w:p/>`, "240"},
		"F2/marcador entre a entrada e o vazio":            {`<w:bookmarkStart w:id="1" w:name="m"/><w:bookmarkEnd w:id="1"/><w:p/>`, "0"},
		"F2/última entrada antes de tabela sem texto":      {`<w:tbl><w:tr><w:tc><w:p/></w:tc></w:tr></w:tbl><w:p><w:r><w:t>fim</w:t></w:r></w:p>`, "240"},
	} {
		t.Run(nome, func(t *testing.T) {
			_, documentoXML := aplicarLista(t, pacoteLista(t, paragrafoLista("", almeida, "")+caso.seguinte+sectPrDiferenteDoPlano, ""), planoConfirmado(0))
			conferirPropriedadesF1(t, documentoXML, 0, caso.depois)
		})
	}
	t.Run("F2/entrelinha não declarada", func(t *testing.T) {
		plano := planoConfirmado(0)
		plano.ListaReferencias.Entrelinha = 0
		_, documentoXML := aplicarLista(t, pacoteLista(t, paragrafoLista("", almeida, "")+sectPrDiferenteDoPlano, ""), plano)
		assert.Equal(t, map[string]string{"before": "0", "beforeAutospacing": "0", "after": "240", "afterAutospacing": "0"},
			unicaPropriedade(t, propriedadesDoParagrafo(t, documentoXML, 0), "spacing"))
	})
}

func TestListaReferenciasIntegracao(t *testing.T) {
	t.Run("I1", func(t *testing.T) {
		pacote := pacoteLista(t, corpoX1, "")
		plano := planoDoPacote(t, pacote, perfilV4(t), indiceF1)
		doc := abrirParaSubstituicao(t, pacote)
		require.NoError(t, doc.AplicarPlano(plano, MargensComplementares{}))
		primeira := salvarSubstituicao(t, doc)
		esperado := lerParte(t, primeira, "word/document.xml")
		require.Equal(t, ordemX1, textosDoCorpo(t, primeira), "a primeira aplicação reordena")

		require.NoError(t, doc.AplicarPlano(plano, MargensComplementares{}))
		assert.Equal(t, string(esperado), string(lerParte(t, salvarSubstituicao(t, doc), "word/document.xml")), "I1/a mesmo Documento")
		_, reaberto := aplicarLista(t, primeira, plano)
		assert.Equal(t, string(esperado), string(reaberto), "I1/b pacote reaberto")
	})

	t.Run("I2", func(t *testing.T) {
		pacote := pacoteLista(t, corpoX3(t, `<w:tab/>`), "")
		saida, _ := aplicarLista(t, pacote, planoDoPacote(t, pacote, perfilV4(t), indiceF1))
		antes, depois := textosDoCorpo(t, pacote), textosDoCorpo(t, saida)
		require.NotEqual(t, antes, depois, "pré-condição: a lista foi reordenada")
		slices.Sort(antes)
		slices.Sort(depois)
		assert.Equal(t, antes, depois)
		require.Contains(t, listarPartes(t, pacote), "word/media/image1.png")
		alteradas := []string{"word/document.xml", "word/_rels/document.xml.rels", "[Content_Types].xml"}
		for _, parte := range listarPartes(t, pacote) {
			if !slices.Contains(alteradas, parte) {
				assert.Equal(t, lerParte(t, pacote, parte), lerParte(t, saida, parte), parte)
			}
		}
	})

	t.Run("I3", func(t *testing.T) {
		pacote := pacoteLista(t, corpoX1, "")
		saida, documentoXML := aplicarLista(t, pacote, planoDoPacote(t, pacote, perfilV3(t), indiceF1))
		assert.Equal(t, textosDoCorpo(t, pacote), textosDoCorpo(t, saida))
		_, nos, err := analisarXMLPagina(documentoXML)
		require.NoError(t, err)
		for _, no := range nos {
			assert.NotContains(t, []string{"b", "jc", "contextualSpacing"}, no.nome.Local)
		}
		for _, ordinal := range []int{1, 3, 4} {
			assert.Equal(t, map[string]string{"line": "240", "lineRule": "auto"},
				unicaPropriedade(t, propriedadesDoParagrafo(t, documentoXML, ordinal), "spacing"))
		}
	})

	const sentinela = "SENTINELA-LISTA"
	corpoI4 := paragrafoLista("", sentinela, "") + `<w:tbl><w:tr><w:tc><w:p/></w:tc></w:tr></w:tbl>` + paragrafoLista("", brito, "") + sectPrDiferenteDoPlano
	for nome, lista := range map[string]formatador.ListaReferencias{
		"I4/a entrada inexistente":            {Entradas: []int{99}, Ordenar: true},
		"I4/a primeiro ordinal fora do corpo": {Entradas: []int{3}, Ordenar: true},
		"I4/b entrada em tabela":              {Entradas: []int{1}, Ordenar: true},
		"I4/c automática inexistente":         {Automatica: []int{99}},
		"I4/automática em tabela":             {Automatica: []int{1}},
		// Só crescente: repetido ou fora de ordem trocaria parágrafos errados.
		"I4/entrada repetida":          {Entradas: []int{0, 0}, Ordenar: true},
		"I4/entradas fora de ordem":    {Entradas: []int{2, 0}, Ordenar: true},
		"I4/automática repetida":       {Automatica: []int{0, 0}},
		"I4/automáticas fora de ordem": {Automatica: []int{2, 0}},
		"I4/entrada negativa":          {Entradas: []int{-1}, Ordenar: true},
		// O ordinal inválido vem antes da escolha: a lista não reconhecida não o esconde.
		"I4/automática não reconhecida e inexistente": {Automatica: []int{0, 99}},
	} {
		t.Run(nome, func(t *testing.T) {
			pacote := docxSintetico(t, alinhamentoFixture(corpoI4))
			doc := abrirParaSubstituicao(t, pacote)
			err := doc.AplicarPlano(planoDaLista(lista), MargensComplementares{})
			require.Error(t, err)
			var validacao *errors.ErroValidacao
			require.True(t, errors.Como(err, &validacao), "erro foi %T", err)
			require.NotEmpty(t, validacao.Campos)
			assert.Equal(t, "referencias", validacao.Campos[0].Campo)
			assert.NotContains(t, fmt.Sprintf("%+v %#v", err, err), sentinela)
			assert.Equal(t, pacote, salvarSubstituicao(t, doc), "nem o delta da página fica")
		})
	}
}

// ---------------------------------------------------------------------------
// E2, U1 e U2 — lista sem confirmação
// ---------------------------------------------------------------------------

func TestListaReferenciasSemConfirmacao(t *testing.T) {
	const heading = `<w:style w:type="paragraph" w:styleId="Heading1"/>`
	const recuo = `<w:pPr><w:ind w:left="709" w:hanging="709"/></w:pPr>`
	comHeading := trocarNoCorpo(t, corpoX1, blocoApendice, strings.Replace(blocoApendice, `<w:p>`, `<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr>`, 1))
	comRecuo := comHeading
	for _, texto := range []string{souza, almeida, brito} {
		comRecuo = trocarNoCorpo(t, comRecuo, paragrafoLista("", texto, ""), paragrafoLista(recuo, texto, ""))
	}

	for nome, corpo := range map[string]string{"E2/a": comHeading, "E2/c": comRecuo} {
		t.Run(nome, func(t *testing.T) {
			pacote := pacoteLista(t, corpo, heading)
			plano := planoDoPacote(t, pacote, perfilV4(t), nil)
			require.NotNil(t, plano.ListaReferencias)
			assert.Empty(t, plano.ListaReferencias.Entradas)
			assert.Equal(t, []int{1, 3, 4}, plano.ListaReferencias.Automatica)

			saida, documentoXML := aplicarLista(t, pacote, plano)
			assert.Equal(t, ordemX1, textosDoCorpo(t, saida))
			for ordinal, depois := range map[int]string{1: "0", 3: "240", 4: "240"} {
				conferirPropriedadesF1(t, documentoXML, ordinal, depois)
				assert.Equal(t, []string{"Revista"}, negritos(t, documentoXML, ordinal))
				if nome == "E2/c" {
					assert.Equal(t, map[string]string{"left": "709", "hanging": "709"},
						unicaPropriedade(t, propriedadesDoParagrafo(t, documentoXML, ordinal), "ind"))
				}
			}
			_, segunda := aplicarLista(t, saida, plano)
			assert.Equal(t, string(documentoXML), string(segunda), "reaplicar não muda bytes")
		})
	}
	t.Run("E2/b", func(t *testing.T) {
		pacote := pacoteLista(t, corpoX1, heading)
		plano := planoDoPacote(t, pacote, perfilV4(t), nil)
		require.NotNil(t, plano.ListaReferencias)
		require.Equal(t, []int{1, 3, 4, 5}, plano.ListaReferencias.Automatica, "pré-condição: o bloco 5 cai na região")
		_, documentoXML := aplicarLista(t, pacote, plano)
		assert.Equal(t, xmlDosBlocosDeTopo(t, lerParte(t, pacote, "word/document.xml"))[1:], xmlDosBlocosDeTopo(t, documentoXML)[1:])
	})

	semApendice := trocarNoCorpo(t, corpoX1, blocoApendice, "")
	planoU1 := func(t *testing.T, entradas ...int) formatador.Plano {
		definicao := perfilV4(t)
		return formatador.Plano{Pagina: definicao.Pagina, Corpo: definicao.Corpo, ReferenciasCorpo: []int{0},
			ListaReferencias: &formatador.ListaReferencias{Perfil: *definicao.ListaReferencias, Entrelinha: 1, Automatica: []int{1, 3, 4}, Entradas: entradas}}
	}
	t.Run("U1/controle", func(t *testing.T) {
		saida, documentoXML := aplicarLista(t, pacoteLista(t, semApendice, ""), planoU1(t))
		assert.Equal(t, ordemX1[:5], textosDoCorpo(t, saida))
		conferirPropriedadesF1(t, documentoXML, 4, "240")
	})
	const semAutor = "Disponível em: https://exemplo.org/2019."
	const estranho = `<w:pPr><x:y xmlns:x="urn:sintetico"/></w:pPr>`
	foraDeOrdem := `<w:pPr><w:jc w:val="both"/><w:spacing w:after="10"/></w:pPr>`
	for _, caso := range []struct {
		nome     string
		trocas   [][2]string
		entradas []int
	}{
		{"U1/a entrada não reconhecida", [][2]string{{brito, semAutor}}, nil},
		// Ordenar aceita esta; só Reconhecidas a barra.
		{"U1/a entrada com autor e sem ano", [][2]string{{brito, "CAPES. Agradecemos a bolsa concedida."}}, nil},
		{"U1/b numPr direto", [][2]string{{paragrafoLista("", brito, ""), paragrafoLista(`<w:pPr><w:numPr><w:numId w:val="1"/></w:numPr></w:pPr>`, brito, "")}}, nil},
		{"U1/c w:sdt", [][2]string{{paragrafoLista("", brito, ""), `<w:sdt><w:sdtContent><w:p/></w:sdtContent></w:sdt>` + paragrafoLista("", brito, "")}}, nil},
		{"U1/d pPr com filho estranho", [][2]string{{paragrafoLista("", brito, ""), paragrafoLista(estranho, brito, "")}}, nil},
		{"U1/e pPr fora de ordem", [][2]string{{brito, semAutor}, {paragrafoLista("", almeida, ""), paragrafoLista(foraDeOrdem, almeida, "")}}, nil},
		{"U1/f sem segunda tentativa", [][2]string{{paragrafoLista("", brito, ""), paragrafoLista(estranho, brito, "")}}, []int{1, 3}},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			corpo := semApendice
			for _, troca := range caso.trocas {
				corpo = trocarNoCorpo(t, corpo, troca[0], troca[1])
			}
			pacote := pacoteLista(t, corpo, "")
			_, documentoXML := aplicarLista(t, pacote, planoU1(t, caso.entradas...))
			assert.Equal(t, xmlDosBlocosDeTopo(t, lerParte(t, pacote, "word/document.xml"))[1:], xmlDosBlocosDeTopo(t, documentoXML)[1:])
			margens := secaoUnica(t, documentoXML, "pgMar")
			assert.Equal(t, []string{"1701", "1134", "1134", "1701"}, []string{margens["top"], margens["right"], margens["bottom"], margens["left"]})
			assert.Equal(t, "11906", secaoUnica(t, documentoXML, "pgSz")["w"])
		})
	}

	t.Run("U2", func(t *testing.T) {
		corpo := trocarNoCorpo(t, semApendice, paragrafoLista("", brito, ""), paragrafoLista(`<w:pPr><w:numPr><w:numId w:val="1"/></w:numPr></w:pPr>`, brito, ""))
		pacote := pacoteLista(t, corpo, "")
		plano := planoDoPacote(t, pacote, perfilV4(t), map[int]cdm.Papel{1: cdm.Referencia, 3: cdm.Referencia})
		require.NotNil(t, plano.ListaReferencias)
		require.Equal(t, []int{1, 3}, plano.ListaReferencias.Entradas)
		require.Equal(t, []int{1, 3, 4}, plano.ListaReferencias.Automatica)

		saida, documentoXML := aplicarLista(t, pacote, plano)
		assert.Equal(t, textosDoCorpo(t, pacote), textosDoCorpo(t, saida))
		conferirPropriedadesF1(t, documentoXML, 1, "0")
		conferirPropriedadesF1(t, documentoXML, 3, "240")
		for _, ordinal := range []int{1, 3} {
			assert.Equal(t, []string{"Revista"}, negritos(t, documentoXML, ordinal))
		}
		assert.Equal(t, xmlDosBlocosDeTopo(t, lerParte(t, pacote, "word/document.xml"))[4], xmlDosBlocosDeTopo(t, documentoXML)[4])
	})
}

// ---------------------------------------------------------------------------
// U3 — teto e custo
// ---------------------------------------------------------------------------

func compiladoComRace() bool {
	info, ok := debug.ReadBuildInfo()
	return ok && slices.Contains(info.Settings, debug.BuildSetting{Key: "-race", Value: "true"})
}

func TestListaReferenciasTetoECusto(t *testing.T) {
	const limite = 20 * time.Second
	mede := !testing.Short() && !compiladoComRace()

	// entradasInversas devolve total entradas em ordem inversa da alfabética.
	entradasInversas := func(total int) []string {
		entradas := make([]string, total)
		for i := range entradas {
			entradas[i] = fmt.Sprintf("SILVA, A. Solo %05d. Revista, v. 1, 2020.", total-i)
		}
		return entradas
	}
	// comSoma completa o título até a soma de bytes pedida, sem passar de 4.096
	// bytes por entrada.
	comSoma := func(soma int) []string {
		entradas := entradasInversas(525)
		for i := range entradas {
			alvo := soma / (len(entradas) - i)
			entradas[i] = strings.Replace(entradas[i], ". Revista", " "+strings.Repeat("x", alvo-len(entradas[i])-1)+". Revista", 1)
			require.Len(t, entradas[i], alvo)
			require.Less(t, alvo, 4096)
			soma -= alvo
		}
		require.Zero(t, soma)
		return entradas
	}
	montar := func(t *testing.T, entradas []string, estilos string) ([]byte, []int) {
		var corpo strings.Builder
		ordinais := make([]int, len(entradas))
		for i, entrada := range entradas {
			corpo.WriteString(paragrafoLista("", entrada, ""))
			ordinais[i] = i
		}
		return pacoteLista(t, corpo.String()+sectPrDiferenteDoPlano, estilos), ordinais
	}

	t.Run("U3/a custo", func(t *testing.T) {
		total := 5000
		if !mede {
			total = 500
		}
		var estilos strings.Builder
		for i := range 90000 {
			fmt.Fprintf(&estilos, `<w:style w:type="paragraph" w:styleId="E%d"/>`, i)
		}
		entradas := entradasInversas(total)
		pacote, ordinais := montar(t, entradas, estilos.String())
		doc := abrirParaSubstituicao(t, pacote)
		inicio := time.Now()
		require.NoError(t, doc.AplicarPlano(planoDaLista(formatador.ListaReferencias{Automatica: ordinais}), MargensComplementares{}))
		if gasto := time.Since(inicio); mede {
			t.Logf("U3/a: %v com %d entradas", gasto, total)
			assert.Less(t, gasto, limite)
		}
		slices.Reverse(entradas)
		assert.True(t, slices.Equal(entradas, textosDoCorpo(t, salvarSubstituicao(t, doc))), "a lista sai em ordem crescente")
	})

	const teto = 2 << 20
	for _, caso := range []struct {
		nome     string
		entradas func() []string
		reordena bool
	}{
		{"U3/b 5.001 entradas", func() []string { return entradasInversas(5001) }, false},
		{"U3/c 2 MiB", func() []string { return comSoma(teto) }, true},
		{"U3/c 2 MiB + 1 byte", func() []string { return comSoma(teto + 1) }, false},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			entradas := caso.entradas()
			pacote, ordinais := montar(t, entradas, "")
			saida, documentoXML := aplicarLista(t, pacote, planoDaLista(formatador.ListaReferencias{Automatica: ordinais}))
			if caso.reordena {
				slices.Reverse(entradas)
				assert.True(t, slices.Equal(entradas, textosDoCorpo(t, saida)), "no teto a lista ainda é ordenada")
				return
			}
			assert.True(t, slices.Equal(xmlDosBlocosDeTopo(t, lerParte(t, pacote, "word/document.xml")), xmlDosBlocosDeTopo(t, documentoXML)),
				"acima do teto nenhum parágrafo da lista muda")
		})
	}
	t.Run("U3/confirmada acima do teto", func(t *testing.T) {
		entradas := entradasInversas(5001)
		pacote, ordinais := montar(t, entradas, "")
		saida, documentoXML := aplicarLista(t, pacote, planoConfirmado(ordinais...))
		assert.True(t, slices.Equal(entradas, textosDoCorpo(t, saida)), "a ordem fica")
		assert.Equal(t, "left", alinhamentoDoOrdinal(t, documentoXML, 0))
		assert.Empty(t, negritos(t, documentoXML, 0))
	})
}

// Só a lista automática cala a recusa; a confirmada pelo usuário devolve o erro.
func TestListaReferenciasRecusaDoDocumento(t *testing.T) {
	for nome, caso := range map[string]struct {
		lista formatador.ListaReferencias
		erro  bool
	}{
		"E2/automática fica como está": {formatador.ListaReferencias{Automatica: []int{0}}, false},
		"I4/confirmada devolve o erro": {formatador.ListaReferencias{Entradas: []int{0}}, true},
	} {
		t.Run(nome, func(t *testing.T) {
			pacote := docxSintetico(t, []byte(`<w:document xmlns:w="`+espacoNomesW+`"/>`))
			doc, err := Abrir(strings.NewReader(string(pacote)), int64(len(pacote)))
			require.NoError(t, err)
			err = doc.aplicarListaReferencias(caso.lista)
			if !caso.erro {
				require.NoError(t, err)
				return
			}
			var validacao *errors.ErroValidacao
			require.True(t, errors.Como(err, &validacao))
		})
	}
}
