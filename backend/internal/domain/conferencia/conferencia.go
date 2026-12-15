// Package conferencia compara o texto de um artigo com as exigências de uma
// revista. Só lê: não altera o documento e não decide layout.
package conferencia

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Situacao é o veredito de uma regra.
type Situacao string

// Verificar marca o que depende de leitura humana.
const (
	Cumpre    Situacao = "cumpre"
	NaoCumpre Situacao = "nao_cumpre"
	Verificar Situacao = "verificar"
)

// Achado é o resultado de uma regra. Detalhe cita trechos do próprio
// documento: vai só para o dono, nunca para log.
type Achado struct {
	Regra    string   `json:"regra"`
	Titulo   string   `json:"titulo"`
	Situacao Situacao `json:"situacao"`
	Detalhe  string   `json:"detalhe"`
}

// Conferir avalia o texto, um parágrafo por item, na ordem do documento, com
// as regras da revista.
func Conferir(paragrafos []string, revista Revista) []Achado {
	corpo, referencias := separarReferencias(paragrafos)
	citacoes := extrairCitacoes(corpo)
	var achados []Achado
	for _, regra := range revista.Regras {
		switch regra.Tipo {
		case TipoTamanho:
			achados = append(achados, conferirTamanho(paragrafos, regra.MaximoCaracteres))
		case TipoResumo:
			achados = append(achados, conferirResumos(paragrafos, regra))
		case TipoTabelasFiguras:
			achados = append(achados, conferirTabelasEFiguras(corpo))
		case TipoCitacoes:
			achados = append(achados, conferirCitacoes(citacoes, referencias)...)
		case TipoMaiusculas:
			achados = append(achados, conferirMaiusculas(citacoes))
		}
	}
	return achados
}

func achado(regra, titulo string, situacao Situacao, detalhe string) Achado {
	return Achado{Regra: regra, Titulo: titulo, Situacao: situacao, Detalhe: detalhe}
}

// lista junta os problemas de uma regra; sem problema, a regra é cumprida.
func lista(regra, titulo string, situacao Situacao, problemas []string) Achado {
	if len(problemas) == 0 {
		return achado(regra, titulo, Cumpre, "")
	}
	return achado(regra, titulo, situacao, strings.Join(problemas, " · "))
}

func conferirTamanho(paragrafos []string, maximo int) Achado {
	total := 0
	for _, paragrafo := range paragrafos {
		total += utf8.RuneCountInString(paragrafo)
	}
	situacao := Cumpre
	if total > maximo {
		situacao = NaoCumpre
	}
	return achado("caracteres", "Tamanho do manuscrito", situacao,
		fmt.Sprintf("%d caracteres com espaços; o limite é %d", total, maximo))
}

func conferirResumos(paragrafos []string, regra Regra) Achado {
	const titulo = "Resumos"
	tolerancia := regra.Tolerancia
	if tolerancia == 0 {
		tolerancia = toleranciaPadrao
	}
	alvo := float64(regra.Palavras)
	var faltam, fora, contagens []string
	for _, lingua := range regra.Linguas {
		palavras, achou := palavrasDoResumo(paragrafos, lingua.Rotulos)
		if !achou {
			faltam = append(faltam, "falta "+lingua.Nome)
			continue
		}
		contagens = append(contagens, fmt.Sprintf("%s: %d palavras", lingua.Nome, palavras))
		if math.Abs(float64(palavras)-alvo) > tolerancia*alvo {
			fora = append(fora, fmt.Sprintf("%s com %d palavras (pede cerca de %d)", lingua.Nome, palavras, regra.Palavras))
		}
	}
	switch {
	case len(faltam) > 0:
		return achado("resumo", titulo, NaoCumpre, strings.Join(append(faltam, fora...), " · "))
	case len(fora) > 0:
		return achado("resumo", titulo, Verificar, strings.Join(fora, " · "))
	}
	return achado("resumo", titulo, Cumpre, strings.Join(contagens, " · "))
}

// ponytail: o resumo é o parágrafo que começa pelo rótulo (ou o seguinte,
// quando o rótulo está sozinho). Resumo em vários parágrafos conta só o 1º.
func palavrasDoResumo(paragrafos []string, rotulos []string) (int, bool) {
	for i, paragrafo := range paragrafos {
		texto := strings.TrimSpace(paragrafo)
		for _, rotulo := range rotulos {
			resto, ok := strings.CutPrefix(strings.ToLower(texto), rotulo)
			if !ok {
				continue
			}
			resto = strings.TrimLeft(resto, " :.-–—")
			if resto == "" && i+1 < len(paragrafos) {
				resto = paragrafos[i+1]
			}
			return len(strings.Fields(resto)), true
		}
	}
	return 0, false
}

var (
	legenda  = regexp.MustCompile(`^\s*(Tabela|Figura|Quadro)\s+(\d+)\s*[.:\-–—]`)
	mencao   = regexp.MustCompile(`\b(Tabelas?|Figuras?|Quadros?)\s+(\d+)`)
	entrePar = regexp.MustCompile(`\(([^()]*\b(?:19|20)\d\d[a-z]?\b[^()]*)\)`)
	noTexto  = regexp.MustCompile(`(\p{Lu}[\p{L}'-]+)(?:\s+et al\.?)?\s+\(((?:19|20)\d\d)[a-z]?\)`)
	autorAno = regexp.MustCompile(`^\s*(.*?\p{L}.*?),\s*((?:19|20)\d\d)`)
)

func conferirTabelasEFiguras(corpo []string) Achado {
	existentes := map[string]bool{}
	for _, paragrafo := range corpo {
		if m := legenda.FindStringSubmatch(paragrafo); m != nil {
			existentes[m[1]+" "+m[2]] = true
		}
	}
	var semLegenda []string
	for _, paragrafo := range corpo {
		for _, m := range mencao.FindAllStringSubmatch(paragrafo, -1) {
			nome := strings.TrimSuffix(m[1], "s") + " " + m[2]
			if !existentes[nome] && !slices.Contains(semLegenda, nome) {
				semLegenda = append(semLegenda, nome)
			}
		}
	}
	for i := range semLegenda {
		semLegenda[i] += " é citada, mas não há legenda com esse número"
	}
	return lista("tabelas_figuras", "Tabelas e figuras citadas existem", NaoCumpre, semLegenda)
}

const tamanhoMinimoDeFrase = 40

type citacao struct {
	autores         string
	ano             string
	entreParenteses bool
}

func extrairCitacoes(corpo []string) []citacao {
	var citacoes []citacao
	for _, paragrafo := range corpo {
		for _, grupo := range entrePar.FindAllStringSubmatch(paragrafo, -1) {
			// "(SILVA; SOUZA, 2020)": autores sem ano pertencem à parte seguinte.
			autores := ""
			for _, parte := range strings.Split(grupo[1], ";") {
				m := autorAno.FindStringSubmatch(parte)
				if m == nil {
					autores += strings.TrimSpace(parte) + "; "
					continue
				}
				citacoes = append(citacoes, citacao{autores: strings.TrimSpace(autores + m[1]), ano: m[2], entreParenteses: true})
				autores = ""
			}
		}
		// Célula ou cabeçalho de tabela ("Café (2024)") não é frase com citação.
		if utf8.RuneCountInString(paragrafo) < tamanhoMinimoDeFrase {
			continue
		}
		for _, m := range noTexto.FindAllStringSubmatch(paragrafo, -1) {
			citacoes = append(citacoes, citacao{autores: m[1], ano: m[2]})
		}
	}
	return citacoes
}

// sobrenome é o trecho que identifica o primeiro autor de uma citação.
func sobrenome(autores string) string {
	autores = strings.TrimSpace(autores)
	for _, separador := range []string{";", " et al", " e ", " & ", ","} {
		autores, _, _ = strings.Cut(autores, separador)
	}
	return strings.TrimSpace(autores)
}

// temPalavra evita que "REIS" case dentro de "FREITAS".
func temPalavra(texto, palavra string) bool {
	texto, palavra = strings.ToUpper(texto), strings.ToUpper(palavra)
	for inicio := 0; palavra != ""; {
		i := strings.Index(texto[inicio:], palavra)
		if i < 0 {
			break
		}
		i += inicio
		antes, _ := utf8.DecodeLastRuneInString(texto[:i])
		depois, _ := utf8.DecodeRuneInString(texto[i+len(palavra):])
		if !unicode.IsLetter(antes) && !unicode.IsLetter(depois) {
			return true
		}
		inicio = i + len(palavra)
	}
	return false
}

// referenciaNormalizada guarda a autoria já em maiúsculas, feita uma vez por
// referência: o custo de casar citações não depende de reprocessar o texto.
type referenciaNormalizada struct {
	autoria string
	inteira string
}

func normalizar(referencia string) referenciaNormalizada {
	autoria := []rune(referencia)
	autoria = autoria[:min(len(autoria), 200)]
	return referenciaNormalizada{autoria: strings.ToUpper(string(autoria)), inteira: referencia}
}

// casa procura o sobrenome no trecho de autoria e o ano na referência inteira.
func casa(c citacao, referencia referenciaNormalizada) bool {
	return temPalavra(referencia.autoria, sobrenome(c.autores)) && strings.Contains(referencia.inteira, c.ano)
}

// Teto de itens distintos: acima disso o custo (citações × referências) passa
// de razoável para uma requisição síncrona, e o achado vira "verificar".
const maximoItensConferidos = 5000

// unicas mantém uma citação por (sobrenome, ano), na ordem em que aparecem.
func unicas(citacoes []citacao) []citacao {
	vistas := map[string]bool{}
	var resultado []citacao
	for _, c := range citacoes {
		chave := strings.ToUpper(sobrenome(c.autores)) + "|" + c.ano
		if !vistas[chave] {
			vistas[chave] = true
			resultado = append(resultado, c)
		}
	}
	return resultado
}

func separarReferencias(paragrafos []string) (corpo, referencias []string) {
	for i, paragrafo := range paragrafos {
		titulo := strings.ToLower(strings.TrimSpace(paragrafo))
		if titulo != "referências" && titulo != "referencias" && titulo != "references" {
			continue
		}
		for _, referencia := range paragrafos[i+1:] {
			if utf8.RuneCountInString(strings.TrimSpace(referencia)) > 30 {
				referencias = append(referencias, strings.TrimSpace(referencia))
			}
		}
		return paragrafos[:i], referencias
	}
	return paragrafos, nil
}

func conferirCitacoes(citacoes []citacao, referencias []string) []Achado {
	const tituloSem, tituloNao = "Toda citação tem referência", "Toda referência é citada"
	if len(referencias) == 0 {
		detalhe := `não encontrei a lista sob o título "Referências"`
		return []Achado{
			achado("citacoes_sem_referencia", tituloSem, Verificar, detalhe),
			achado("referencias_nao_citadas", tituloNao, Verificar, detalhe),
		}
	}
	citacoes = unicas(citacoes)
	if len(citacoes) > maximoItensConferidos || len(referencias) > maximoItensConferidos {
		detalhe := "itens demais para conferir automaticamente; confira à mão"
		return []Achado{
			achado("citacoes_sem_referencia", tituloSem, Verificar, detalhe),
			achado("referencias_nao_citadas", tituloNao, Verificar, detalhe),
		}
	}
	normalizadas := make([]referenciaNormalizada, len(referencias))
	for i, referencia := range referencias {
		normalizadas[i] = normalizar(referencia)
	}
	var semReferencia []string
	citadas := make([]bool, len(referencias))
	for _, c := range citacoes {
		achou := false
		for i, referencia := range normalizadas {
			if casa(c, referencia) {
				achou, citadas[i] = true, true
			}
		}
		if nome := sobrenome(c.autores) + ", " + c.ano; !achou && !slices.Contains(semReferencia, nome) && !temDigito(nome, c.ano) {
			semReferencia = append(semReferencia, nome)
		}
	}
	var naoCitadas []string
	for i, referencia := range referencias {
		if !citadas[i] {
			trecho := []rune(referencia)
			naoCitadas = append(naoCitadas, string(trecho[:min(len(trecho), 60)])+"…")
		}
	}
	return []Achado{
		lista("citacoes_sem_referencia", tituloSem, Verificar, semReferencia),
		lista("referencias_nao_citadas", tituloNao, NaoCumpre, naoCitadas),
	}
}

// temDigito descarta códigos de amostra como "A298 (2023)".
func temDigito(nome, ano string) bool {
	return strings.ContainsFunc(strings.TrimSuffix(nome, ano), unicode.IsDigit)
}

func conferirMaiusculas(citacoes []citacao) Achado {
	var erradas []string
	for _, c := range citacoes {
		nome := sobrenome(c.autores)
		texto := strings.TrimSpace(c.autores) + ", " + c.ano
		if c.entreParenteses && nome != strings.ToUpper(nome) && !strings.ContainsFunc(nome, unicode.IsDigit) && !slices.Contains(erradas, texto) {
			erradas = append(erradas, texto)
		}
	}
	return lista("maiusculas", "Sobrenomes em maiúsculas entre parênteses", NaoCumpre, erradas)
}
