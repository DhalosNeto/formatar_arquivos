package ooxml

import (
	"bytes"
	"encoding/xml"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/daniel-halos/formatador/internal/domain/formatador"
	"github.com/daniel-halos/formatador/internal/domain/referencia"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// Acima destes tetos a lista não é lida: fica sem ordem e sem destaque novos.
const (
	maximoEntradasLista = 5000
	maximoTextoLista    = 2 << 20
	maximoNiveisEstilo  = 32
)

// aplicarListaReferencias ordena, destaca e espaça a lista de referências.
//
// lista.Automatica é tudo ou nada: o dono não pediu a mudança, então qualquer
// dúvida, inclusive um mutador que recuse o documento, deixa a lista como está.
// Em lista.Entradas a dúvida tira só a ordem ou o destaque.
func (documento *Documento) aplicarListaReferencias(lista formatador.ListaReferencias) error {
	var recusa *errors.ErroValidacao
	dados, corpo, blocos, err := documento.lerBlocosDaLista()
	if len(lista.Automatica) > 0 && errors.Como(err, &recusa) {
		return nil
	}
	if err != nil {
		return err
	}
	if !saoParagrafos(blocos, lista.Entradas) || !saoParagrafos(blocos, lista.Automatica) {
		return erroReferenciasParagrafos()
	}
	// Uma vez por etapa: lê styles.xml inteiro.
	impedidoPeloEstilo := sync.OnceValue(documento.numeracaoHerdada)

	textos := textosDaLista(dados, blocos, lista.Automatica)
	if referencia.Reconhecidas(textos) && listaMovivel(dados, corpo, blocos, lista.Automatica, impedidoPeloEstilo) {
		copia := *documento
		copia.partesSubstituidas = maps.Clone(documento.partesSubstituidas)
		err := copia.formatarLista(lista, lista.Automatica, textos, referencia.Ordenar(textos))
		if errors.Como(err, &recusa) {
			return nil
		}
		if err != nil {
			return err
		}
		documento.partesSubstituidas = copia.partesSubstituidas
		return nil
	}

	if len(lista.Entradas) == 0 {
		return nil
	}
	textos = textosDaLista(dados, blocos, lista.Entradas)
	var ordem []int
	if lista.Ordenar && textos != nil && listaMovivel(dados, corpo, blocos, lista.Entradas, impedidoPeloEstilo) {
		ordem = referencia.Ordenar(textos)
	}
	return documento.formatarLista(lista, lista.Entradas, textos, ordem)
}

func (documento *Documento) lerBlocosDaLista() (dados []byte, corpo *noXMLPagina, blocos []*noXMLPagina, err error) {
	dados, _, err = novoPreflightRecuo(documento).lerParte(parteDocumentoPrincipal)
	if err != nil {
		return nil, nil, nil, err
	}
	corpo, err = corpoXMLParagrafos(dados)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, filho := range corpo.filhos {
		if _, bloco := tipoDoElemento(filho.nome); bloco {
			blocos = append(blocos, filho)
		}
	}
	return dados, corpo, blocos, nil
}

// saoParagrafos exige ordinais crescentes, como Planejar os entrega: repetido ou
// fora de ordem trocaria parágrafos errados.
func saoParagrafos(blocos []*noXMLPagina, ordinais []int) bool {
	anterior := -1
	for _, ordinal := range ordinais {
		if ordinal <= anterior || ordinal >= len(blocos) || !ehElementoW(blocos[ordinal].nome, "p") {
			return false
		}
		anterior = ordinal
	}
	return true
}

// textosDaLista devolve o texto de cada entrada, ou nil acima dos tetos.
func textosDaLista(dados []byte, blocos []*noXMLPagina, entradas []int) []string {
	if len(entradas) > maximoEntradasLista {
		return nil
	}
	var textos []string
	total := 0
	for _, ordinal := range entradas {
		texto := textoXML(dados, blocos[ordinal])
		if total += len(texto); total > maximoTextoLista {
			return nil
		}
		textos = append(textos, texto)
	}
	return textos
}

// textoXML junta o texto de um nó: w:t decodificado, w:tab como tabulação e
// w:br e w:cr como quebra.
func textoXML(dados []byte, no *noXMLPagina) string {
	var texto strings.Builder
	escreverTexto(&texto, dados, no)
	return texto.String()
}

func escreverTexto(texto *strings.Builder, dados []byte, no *noXMLPagina) {
	if no.nome.Space == namespaceWord {
		switch no.nome.Local {
		case "pPr", "rPr": // o w:tab de w:tabs é parada de tabulação, não texto
			return
		case "tab":
			texto.WriteByte('\t')
			return
		case "br", "cr":
			texto.WriteByte('\n')
			return
		case "t":
			decodificador := xml.NewDecoder(bytes.NewReader(dados[no.fim:no.fechoInicio]))
			for {
				token, err := decodificador.Token()
				if err != nil {
					return // fim do trecho: o documento inteiro já foi analisado
				}
				if trecho, ok := token.(xml.CharData); ok {
					texto.Write(trecho)
				}
			}
		}
	}
	for _, filho := range no.filhos {
		escreverTexto(texto, dados, filho)
	}
}

func semTexto(dados []byte, paragrafo *noXMLPagina) bool {
	return strings.TrimSpace(textoXML(dados, paragrafo)) == ""
}

// listaMovivel diz se as entradas podem trocar de lugar entre si: da primeira à
// última só pode haver parágrafo simples, que seja entrada ou não tenha texto.
func listaMovivel(dados []byte, corpo *noXMLPagina, blocos []*noXMLPagina, entradas []int, impedidoPeloEstilo func() func(*noXMLPagina) bool) bool {
	vistas := 0
	for _, filho := range corpo.filhos {
		entrada := filho == blocos[entradas[vistas]]
		if vistas == 0 && !entrada {
			continue
		}
		if !ehElementoW(filho.nome, "p") || !conteudoSimples(filho) || !propriedadesSimples(filho) ||
			impedidoPeloEstilo()(filho) || !entrada && !semTexto(dados, filho) {
			return false
		}
		if entrada {
			vistas++
		}
		if vistas == len(entradas) {
			return true
		}
	}
	return false
}

// conteudoSimples é a lista branca do que um parágrafo pode conter: nada que
// aponte para fora dele ou que dependa de onde ele está.
func conteudoSimples(paragrafo *noXMLPagina) bool {
	marcadores := make(map[string]bool)
	for _, filho := range paragrafo.filhos {
		if filho.nome.Space != namespaceWord {
			return false
		}
		switch filho.nome.Local {
		case "pPr", "proofErr":
		case "r":
			if !runSimples(filho) {
				return false
			}
		case "hyperlink":
			for _, run := range filho.filhos {
				if !ehElementoW(run.nome, "r") || !runSimples(run) {
					return false
				}
			}
		case "bookmarkStart", "bookmarkEnd":
			// O marcador só é aceito quando abre e fecha neste parágrafo.
			id := atributoPaginaW(filho, "id")
			fecha := filho.nome.Local == "bookmarkEnd"
			if id == nil || marcadores[id.valor] != fecha {
				return false
			}
			if fecha {
				delete(marcadores, id.valor)
			} else {
				marcadores[id.valor] = true
			}
		default:
			return false
		}
	}
	return len(marcadores) == 0
}

func runSimples(run *noXMLPagina) bool {
	for _, filho := range run.filhos {
		if filho.nome.Space != namespaceWord {
			return false
		}
		switch filho.nome.Local {
		case "rPr", "t", "tab", "cr", "lastRenderedPageBreak":
		case "br":
			if tipo, tem := atributoWordOuNaoQualificado(filho, "type"); tem && tipo != "textWrapping" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// propriedadesSimples recusa numeração, quebra, moldura, revisão e a marca
// oculta (specVanish), que junta o parágrafo ao seguinte. Espera
// parágrafo já aceito por conteudoSimples: ali estes nomes só cabem em w:pPr e
// w:rPr.
func propriedadesSimples(paragrafo *noXMLPagina) bool {
	for _, no := range descendentesXML(paragrafo) {
		if no.nome.Space != namespaceWord {
			continue
		}
		switch no.nome.Local {
		case "numPr", "sectPr", "framePr", "pageBreakBefore", "specVanish", "pPrChange", "ins", "del", "moveFrom", "moveTo", "rPrChange":
			return false
		}
	}
	return true
}

// numeracaoHerdada devolve a função que diz se o estilo do parágrafo impede
// movê-lo: porque numera ou porque não dá para saber.
func (documento *Documento) numeracaoHerdada() func(*noXMLPagina) bool {
	estilos := novoPreflightRecuo(documento)
	if erro := estilos.carregarStyles(); erro != nil || estilos.semStyles {
		return func(*noXMLPagina) bool { return erro != nil }
	}
	padrao, erroPadrao := estilos.estiloPadrao()

	// niveis guarda o tamanho da cadeia basedOn de cada estilo. Acima do máximo é
	// impedimento: numeração, dúvida ou cadeia longa demais.
	const impedido = maximoNiveisEstilo + 1
	niveis := map[string]int{"": 0}
	var contar func(id string) int
	contar = func(id string) int {
		if total, visto := niveis[id]; visto {
			return total
		}
		niveis[id] = impedido // um ciclo volta a este valor
		if len(estilos.porID[id]) != 1 {
			return impedido
		}
		estilo := estilos.porID[id][0]
		if tipo, _ := atributoWordOuNaoQualificado(estilo, "type"); tipo != "paragraph" {
			return impedido
		}
		for _, ppr := range filhosW(estilo, "pPr") {
			if len(filhosW(ppr, "numPr")) > 0 {
				return impedido
			}
		}
		base, err := atributosFilhoW(estilo, "basedOn", "val")
		if err != nil {
			return impedido
		}
		total := 1
		if len(base) == 1 {
			total += contar(base[0])
		}
		niveis[id] = min(total, impedido)
		return niveis[id]
	}

	return func(paragrafo *noXMLPagina) bool {
		id, erro := padrao, erroPadrao
		for _, ppr := range filhosW(paragrafo, "pPr") {
			proprio, err := atributosFilhoW(ppr, "pStyle", "val")
			if err != nil {
				return true
			}
			if len(proprio) == 1 {
				id, erro = proprio[0], nil
			}
		}
		return erro != nil || contar(id) == impedido
	}
}

// formatarLista altera os parágrafos já escolhidos. textos nil é lista acima dos
// tetos, sem destaque; ordem nil mantém a do documento.
func (documento *Documento) formatarLista(lista formatador.ListaReferencias, entradas []int, textos []string, ordem []int) error {
	if err := documento.normalizarOrdemPropriedades(entradas); err != nil {
		return err
	}
	dados, corpo, blocos, err := documento.lerBlocosDaLista()
	if err != nil {
		return err
	}
	espaco, err := vo.PontosParaTwips(lista.Perfil.EspacoEntrePT)
	if err != nil {
		return err
	}
	// O vizinho é o próximo filho do corpo, e não o próximo bloco: um w:sdt no meio
	// tem texto. Marcador não ocupa linha.
	antesDeVazio, vazio := make(map[*noXMLPagina]bool), false
	for _, filho := range slices.Backward(corpo.filhos) {
		if ehElementoW(filho.nome, "bookmarkStart") || ehElementoW(filho.nome, "bookmarkEnd") {
			continue
		}
		antesDeVazio[filho] = vazio
		vazio = ehElementoW(filho.nome, "p") && semTexto(dados, filho)
	}
	// Só entradas trocam de lugar, então o vizinho em branco continua o mesmo.
	porEspaco := make(map[int][]int)
	for _, ordinal := range entradas {
		depois := espaco
		if antesDeVazio[blocos[ordinal]] {
			depois = 0 // o parágrafo vazio já é a linha em branco
		}
		porEspaco[depois] = append(porEspaco[depois], ordinal)
	}

	if textos != nil {
		if err := documento.reescreverEntradas(dados, blocos, entradas, textos, ordem); err != nil {
			return err
		}
	}
	if lista.Entrelinha > 0 {
		if err := documento.AplicarEntrelinha(entradas, lista.Entrelinha); err != nil {
			return err
		}
	}
	if err := documento.AplicarAlinhamento(entradas, lista.Perfil.Alinhamento); err != nil {
		return err
	}
	if err := documento.aplicarPropriedadeParagrafos(entradas, "contextualSpacing", map[string]string{"val": "0"}); err != nil {
		return err
	}
	for depois, ordinais := range porEspaco {
		if err := documento.aplicarPropriedadeParagrafos(ordinais, "spacing", map[string]string{
			"before": "0", "beforeAutospacing": "0", "after": strconv.Itoa(depois), "afterAutospacing": "0",
		}); err != nil {
			return err
		}
	}
	return nil
}

// reescreverEntradas põe em cada posição da lista a entrada que a ordem manda,
// com o destaque dela. Os bytes entre as entradas não saem do lugar.
func (documento *Documento) reescreverEntradas(dados []byte, blocos []*noXMLPagina, entradas []int, textos []string, ordem []int) error {
	edicoes := make([]edicaoXMLPagina, 0, len(entradas))
	tamanho := len(dados)
	for posicao, ordinal := range entradas {
		origem := posicao
		if ordem != nil {
			origem = ordem[posicao]
		}
		paragrafo := blocos[entradas[origem]]
		destaques := destacarTrecho(dados, paragrafo, textos[origem])
		for i := range destaques {
			destaques[i].inicio -= paragrafo.inicio
			destaques[i].fim -= paragrafo.inicio
		}
		original := dados[paragrafo.inicio:paragrafo.fechoFim]
		texto, err := aplicarEdicoesPagina(original, destaques)
		if err != nil {
			return erroXMLPagina()
		}
		// Limitar já aqui evita acumular tags de abertura longas repetidas.
		if tamanho += len(texto) - len(original); tamanho > limiteXMLPagina {
			return erroXMLPagina()
		}
		destino := blocos[ordinal]
		edicoes = append(edicoes, edicaoXMLPagina{inicio: destino.inicio, fim: destino.fechoFim, texto: texto})
	}
	alterado, err := aplicarEdicoesPagina(dados, edicoes)
	if err != nil {
		return erroXMLPagina()
	}
	if bytes.Equal(dados, alterado) {
		return nil
	}
	if _, err := corpoXMLParagrafos(alterado); err != nil {
		return err
	}
	return documento.SubstituirParte(parteDocumentoPrincipal, alterado)
}

// destacarTrecho devolve as edições que põem em negrito o trecho a destacar da
// entrada, ou nil quando não há trecho ou não dá para alterá-lo com segurança.
// Só acrescenta: não tira negrito nem itálico de trecho nenhum.
func destacarTrecho(dados []byte, paragrafo *noXMLPagina, texto string) []edicaoXMLPagina {
	if !conteudoSimples(paragrafo) {
		return nil
	}
	inicio, fim := referencia.Analisar(texto).Destaque()
	var edicoes []edicaoXMLPagina
	posicao := 0
	for _, filho := range paragrafo.filhos {
		tamanho := len(textoXML(dados, filho))
		de, ate := max(inicio-posicao, 0), min(fim-posicao, tamanho)
		posicao += tamanho
		if de >= ate {
			continue
		}
		if !ehElementoW(filho.nome, "r") {
			return nil
		}
		edicao, ok := negritarRun(dados, filho, de, ate, tamanho)
		if !ok {
			return nil
		}
		edicoes = append(edicoes, edicao)
	}
	return edicoes
}

// negritarRun põe em negrito o texto [de, ate) do run, em bytes do texto
// decodificado. Se não for o run inteiro, divide-o em dois ou três com a mesma
// tag de abertura e as mesmas propriedades.
func negritarRun(dados []byte, run *noXMLPagina, de, ate, tamanho int) (edicaoXMLPagina, bool) {
	negrito, err := prepararPropriedadesRun(dados, run, map[string]map[string]string{"b": {"val": "1"}})
	if err != nil {
		return edicaoXMLPagina{}, false
	}
	if de == 0 && ate == tamanho {
		return negrito, true
	}

	cortes := [4]int{0, de, ate, tamanho}
	var conteudos [3][]byte
	var propriedades []byte
	posicao, fimAnterior := 0, run.fim
	for _, filho := range run.filhos {
		if !soEspacoXML(dados[fimAnterior:filho.inicio]) {
			return edicaoXMLPagina{}, false
		}
		fimAnterior = filho.fechoFim
		cru := dados[filho.inicio:filho.fechoFim]
		if filho.nome.Local == "rPr" {
			propriedades = cru
			continue
		}
		if filho.nome.Local == "t" && bytes.IndexByte(dados[filho.fim:filho.fechoInicio], '<') >= 0 {
			return edicaoXMLPagina{}, false
		}
		texto := textoXML(dados, filho)
		if texto == "" { // quebra de página já renderizada ou w:t vazio
			parte := 1
			if posicao < de {
				parte = 0
			} else if posicao >= ate && ate < tamanho {
				parte = 2
			}
			conteudos[parte] = append(conteudos[parte], cru...)
			continue
		}
		for parte := range conteudos {
			a, b := max(cortes[parte]-posicao, 0), min(cortes[parte+1]-posicao, len(texto))
			if a >= b {
				continue
			}
			if b-a < len(texto) {
				conteudos[parte] = append(conteudos[parte], recortarTexto(dados, filho, texto[a:b])...)
			} else {
				conteudos[parte] = append(conteudos[parte], cru...)
			}
		}
		posicao += len(texto)
	}
	if !soEspacoXML(dados[fimAnterior:run.fechoInicio]) {
		return edicaoXMLPagina{}, false
	}

	var saida bytes.Buffer
	for parte, conteudo := range conteudos {
		if len(conteudo) == 0 {
			continue
		}
		saida.Write(dados[run.inicio:run.fim])
		if parte == 1 {
			saida.Write(negrito.texto)
		} else {
			saida.Write(propriedades)
		}
		saida.Write(conteudo)
		saida.WriteString("</" + run.qname + ">")
	}
	return edicaoXMLPagina{inicio: run.inicio, fim: run.fechoFim, texto: saida.Bytes()}, true
}

func soEspacoXML(trecho []byte) bool { return len(bytes.Trim(trecho, " \t\r\n")) == 0 }

// recortarTexto devolve o w:t com só uma parte do texto, que pode começar ou
// terminar em espaço.
func recortarTexto(dados []byte, no *noXMLPagina, texto string) []byte {
	inicio, fim, espaco := no.fim-1, no.fim-1, ` xml:space="preserve"`
	for _, atributo := range no.atributos {
		if atributo.namespace == no.ns["xml"] && atributo.local == "space" {
			inicio, fim, espaco = atributo.valorInicio, atributo.valorFim, "preserve"
		}
	}
	var saida bytes.Buffer
	saida.Write(dados[no.inicio:inicio])
	saida.WriteString(espaco)
	saida.Write(dados[fim:no.fim])
	_ = xml.EscapeText(&saida, []byte(texto)) // bytes.Buffer nunca falha
	saida.WriteString("</" + no.qname + ">")
	return saida.Bytes()
}
