package referencia

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Ordenar devolve a ordem alfabética das entradas: ordem[i] é o índice da
// entrada que ocupa a posição i. Empate mantém a ordem recebida. Devolve nil
// quando há dúvida sobre o autor de alguma entrada.
func Ordenar(entradas []string) []int {
	chaves := chavesDeOrdem(entradas)
	if chaves == nil {
		return nil
	}
	ordem := make([]int, len(chaves))
	for i := range ordem {
		ordem[i] = i
	}
	slices.SortStableFunc(ordem, func(a, b int) int { return strings.Compare(chaves[a], chaves[b]) })
	return ordem
}

// Reconhecidas diz se uma lista que o dono não confirmou pode ser alterada.
// Além do autor, exige uma data: "APÊNDICE A. Questionário" e "CAPES.
// Agradecemos a bolsa" têm a mesma forma de um autor institucional.
func Reconhecidas(entradas []string) bool {
	// Chaves sem dúvida equivalem a Ordenar(entradas) != nil, sem ordenar à toa.
	chaves := chavesDeOrdem(entradas)
	for i, chave := range chaves {
		if strings.HasPrefix(chave, "apendice") || strings.HasPrefix(chave, "anexo") {
			return false
		}
		// Sem campos, anosDaReferencia procura no texto todo: basta para saber se
		// há algum ano e dispensa Analisar.
		if !strings.Contains(entradas[i], "[") && len(anosDaReferencia(Referencia{}, entradas[i])) == 0 {
			return false
		}
	}
	return chaves != nil
}

// chavesDeOrdem devolve a chave de cada entrada, ou nil se a lista é vazia ou
// alguma não tem autor reconhecido. Traços dependem da entrada anterior.
func chavesDeOrdem(entradas []string) []string {
	var chaves []string
	for _, entrada := range entradas {
		if len(entrada) > maximoBytes || !utf8.ValidString(entrada) {
			return nil
		}
		texto := strings.TrimSpace(entrada)
		if _, _, seguinte := lerAutoria(texto, 0); seguinte < 0 || texto[0] == '_' {
			return nil
		}
		chaves = append(chaves, strings.Map(letraDaChave, strings.ToLower(strings.Join(strings.Fields(texto), " "))))
	}
	return chaves
}

// letraDaChave recebe a letra já em minúscula.
//
// ponytail: só dobra acento do Latin-1; Š e Ł ordenam depois de z. Se fizer
// falta, usar golang.org/x/text/collate.
func letraDaChave(r rune) rune {
	switch r {
	case '\'', '’':
		return -1
	case '-':
		return ' '
	case ',':
		return '\x01' // antes do espaço: "SILVA," precede "SILVA JÚNIOR,"
	case 'à', 'á', 'â', 'ã', 'ä', 'å':
		return 'a'
	case 'è', 'é', 'ê', 'ë':
		return 'e'
	case 'ì', 'í', 'î', 'ï':
		return 'i'
	case 'ò', 'ó', 'ô', 'õ', 'ö':
		return 'o'
	case 'ù', 'ú', 'û', 'ü':
		return 'u'
	case 'ç':
		return 'c'
	case 'ñ':
		return 'n'
	case 'ý':
		return 'y'
	}
	if unicode.Is(unicode.Mn, r) {
		return -1
	}
	return r
}

// Destaque devolve o trecho a destacar, em bytes sobre Texto(): o título da obra
// ou, em artigo e capítulo, o da publicação que o contém, sem o subtítulo.
// (0, 0) é sem destaque.
func (r Referencia) Destaque() (inicio, fim int) {
	var campo Campo
	switch r.Tipo {
	case Livro, Tese:
		campo = CampoTitulo
	case Capitulo, Artigo:
		campo = CampoVeiculo
	}
	if r.Revisar || campo == CampoLiteral {
		return 0, 0
	}
	for _, s := range r.Segmentos {
		if s.Campo == campo {
			trecho, _, _ := strings.Cut(s.Texto, ":")
			return inicio, inicio + len(strings.TrimRightFunc(trecho, unicode.IsSpace))
		}
		inicio += len(s.Texto)
	}
	return 0, 0
}
