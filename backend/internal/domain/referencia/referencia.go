// Package referencia lê uma entrada de lista de referências e a divide em
// trechos literais rotulados. Nunca inventa campo: na dúvida, a entrada sai
// inteira como literal, marcada para revisão.
package referencia

import (
	"index/suffixarray"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Tipo é o gênero da obra referenciada.
type Tipo string

// Tese cobre também dissertação.
const (
	Desconhecido Tipo = ""
	Artigo       Tipo = "artigo"
	Livro        Tipo = "livro"
	Capitulo     Tipo = "capitulo"
	Tese         Tipo = "tese"
	Web          Tipo = "web"
)

// Campo é o rótulo de um trecho da entrada.
type Campo string

// CampoLiteral marca o que não foi reconhecido como campo.
const (
	CampoLiteral Campo = ""
	CampoAutor   Campo = "autor"
	CampoTitulo  Campo = "titulo"
	CampoVeiculo Campo = "veiculo"
	CampoAno     Campo = "ano"
	CampoPaginas Campo = "paginas"
	CampoDOI     Campo = "doi"
	CampoURL     Campo = "url"
	CampoAcesso  Campo = "acesso"
)

// Segmento é um trecho da entrada, sem alteração.
type Segmento struct {
	Campo Campo
	Texto string
}

// Referencia é a entrada dividida em segmentos. É conteúdo do documento: não
// vai para log nem para mensagem de erro.
type Referencia struct {
	Tipo      Tipo
	Revisar   bool
	Segmentos []Segmento
}

// Texto devolve a entrada original.
func (r Referencia) Texto() string {
	var texto strings.Builder
	for _, s := range r.Segmentos {
		texto.WriteString(s.Texto)
	}
	return texto.String()
}

// Valores devolve os trechos de um campo, em ordem; nil se ausente.
func (r Referencia) Valores(campo Campo) []string {
	var valores []string
	for _, s := range r.Segmentos {
		if s.Campo == campo {
			valores = append(valores, s.Texto)
		}
	}
	return valores
}

const (
	maximoBytes   = 4096
	maximoAutores = 100
	maximoZona    = 200
)

// Pedaços das expressões abaixo. Em RE2, \s não inclui o espaço rígido.
const (
	esp       = `[\s\x{A0}]`
	ano       = `(?:19|20)\d\d[a-z]?\b`
	particula = `(?:de|da|do|dos|das|van|von|der)\b`
	maiuscula = `\p{Lu}[\p{Lu}\p{M}'’-]*`
	palavra   = `\p{Lu}[\p{L}\p{M}'’-]+`
	inicial   = `\p{Lu}\p{M}*\.`
	iniciais  = inicial + `(?:` + esp + `*-?` + inicial + `)*`
	imprenta  = `\p{Lu}[^.:?!]*:` + esp + `*[\p{Lu}\p{Nd}][^.:,]*(?:,` + esp + `*(?:` + ano + `|\[s\.` + esp + `*d\.\])|\.|$)`
	mes       = `(?:jan(?:eiro)?|fev(?:ereiro)?|mar(?:ço)?|abr(?:il)?|maio?|jun(?:ho)?|jul(?:ho)?|ago(?:sto)?|set(?:embro)?|out(?:ubro)?|nov(?:embro)?|dez(?:embro)?)\.?`
)

var (
	autorPessoal = regexp.MustCompile(`^(?:(?:` + maiuscula + `|(?i:` + particula + `))` + esp + `+)*` + maiuscula + `,` + esp + `*` +
		`(?:` + iniciais + `|` + palavra + `(?:` + esp + `+(?:` + palavra + `|` + particula + `))*(?:` + esp + `+` + iniciais + `)?)` +
		`(?:` + esp + `+` + particula + `)*`)
	autorUnico     = regexp.MustCompile(`^(?:_{3,}|\p{Lu}[^\p{Ll}.,;:?!()]*[^\p{Ll}.,;:?!()\s\x{A0}](?:` + esp + `+\(\p{Lu}[^\p{Ll}.,;()]*\))?)`)
	entreAutores   = regexp.MustCompile(`^` + esp + `*;` + esp + `*`)
	depoisDeAutor  = regexp.MustCompile(`^(?:` + esp + `+et` + esp + `+al\.)?(?:` + esp + `*\((?i:orgs?|ed|coord)\.\))?(?:` + esp + `*\((` + ano + `)\))?(\.?)` + esp + `+`)
	inicioDeFrase  = regexp.MustCompile(`^[\p{Lu}\p{Lt}\p{Lo}\p{Nd}"'“‘«]`)
	fimDeFrase     = regexp.MustCompile(`[.?!]` + esp + `+`)
	inicioDaCauda  = regexp.MustCompile(`(?i)\bdoi\b|https?://|\bwww\.|Disponível` + esp + `+em:|Acesso` + esp + `+em:`)
	tese           = regexp.MustCompile(`^(?:` + ano + `\.` + esp + `+)?(?:\d+` + esp + `*f\.` + esp + `+)?(?:Tese|Dissertação)` + esp + `*\(`)
	dentroDe       = regexp.MustCompile(`^(?i:in):` + esp + `*`)
	periodico      = regexp.MustCompile(`^([^.?!:]*[^.?!:\s\x{A0}])` + esp + `*,` + esp + `*[vn]\.` + esp + `*\d`)
	edicaoImprenta = regexp.MustCompile(`^(?:\d+[.ª]?` + esp + `*ed\.` + esp + `+)?` + imprenta)
	disponivel     = regexp.MustCompile(`(?i)Disponível` + esp + `+em:`)
	endereco       = regexp.MustCompile(`(?i)Disponível` + esp + `+em:` + esp + `*<?` + esp + `*((?:https?://|www\.)[\p{L}\p{N}][^\s\x{A0}<>]*)`)
	enderecoDOI    = regexp.MustCompile(`(?i)^(?:https?://)?(?:www\.|dx\.)?doi\.org/`)
	doi            = regexp.MustCompile(`\b10\.\d{4,9}/[^\s\x{A0}]+`)
	acesso         = regexp.MustCompile(`(?i)Acesso` + esp + `+em:` + esp + `*(\d{1,2}º?` + esp + `+(?:de` + esp + `+)?` + mes + esp + `+(?:de` + esp + `+)?\d{4})\b`)
	// O número antes de "p." é total de páginas ("120 p."), não intervalo.
	paginas     = regexp.MustCompile(`(?:^|[^\d\s\x{A0}]` + esp + `+|[.,;:(])p\.` + esp + `*(\d+(?:` + esp + `*[-–—]` + esp + `*\d+)?)(?:[^\p{L}\p{N}–—-]|$)`)
	anoNoTitulo = regexp.MustCompile(`[(\[](` + ano + `)[)\]]`)
	// As primeiras alternativas consomem ISSN, volume, número e páginas, que não são ano.
	anoSolto = regexp.MustCompile(`\bISSN:?` + esp + `*\d{4}-\d{3}[\dXx]\b|\b[vnp]\.` + esp + `*\d+(?:` + esp + `*[-–—]` + esp + `*\d+)?|\b\d+` + esp + `*[pf]\.|\b(` + ano + `)`)

	particulasIniciais = regexp.MustCompile(`^(?:(?i:` + particula + `) )+`)
)

// marca rotula entrada[inicio:fim]; a marca vazia é campo ausente.
type marca struct {
	inicio, fim int
	campo       Campo
}

func (m marca) ausente() bool { return m.fim == 0 }

// Analisar divide uma entrada (um parágrafo) em segmentos. Texto() do resultado
// é sempre igual à entrada.
func Analisar(entrada string) Referencia {
	tipo, revisar, marcas := reconhecer(entrada)
	if tipo == Desconhecido {
		revisar, marcas = true, nil
	}
	return Referencia{Tipo: tipo, Revisar: revisar, Segmentos: particionar(entrada, marcas)}
}

// particionar cobre a entrada inteira: o que não tem marca vira literal, e
// marca sobreposta à anterior é descartada.
func particionar(entrada string, marcas []marca) []Segmento {
	slices.SortFunc(marcas, func(a, b marca) int { return a.inicio - b.inicio })
	var segmentos []Segmento
	fim := 0
	for _, m := range marcas {
		if m.inicio < fim || m.fim <= m.inicio {
			continue
		}
		if m.inicio > fim {
			segmentos = append(segmentos, Segmento{CampoLiteral, entrada[fim:m.inicio]})
		}
		segmentos = append(segmentos, Segmento{m.campo, entrada[m.inicio:m.fim]})
		fim = m.fim
	}
	if fim < len(entrada) {
		segmentos = append(segmentos, Segmento{CampoLiteral, entrada[fim:]})
	}
	return segmentos
}

// achar aplica a expressão a s[de:ate] e devolve posições relativas a s.
func achar(expressao *regexp.Regexp, s string, de, ate int) []int {
	m := expressao.FindStringSubmatchIndex(s[de:ate])
	for i := range m {
		if m[i] >= 0 {
			m[i] += de
		}
	}
	return m
}

func reconhecer(entrada string) (tipo Tipo, revisar bool, marcas []marca) {
	if len(entrada) > maximoBytes || !utf8.ValidString(entrada) {
		return Desconhecido, true, nil
	}
	// Só corta o fim: as posições em s valem também na entrada.
	s := strings.TrimRightFunc(entrada, unicode.IsSpace)
	p := len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
	autores, anoDoAutor, p := lerAutoria(s, p)
	if p < 0 {
		return Desconhecido, true, nil
	}
	titulo, p := lerFrase(s, p, CampoTitulo)
	if p < 0 {
		return Desconhecido, true, nil
	}
	cauda := len(s)
	if m := achar(inicioDaCauda, s, p, len(s)); m != nil {
		cauda = m[0]
	}
	meio := max(p, len(strings.TrimRightFunc(s[:cauda], unicode.IsSpace)))

	tipo, veiculo, livre := classificar(s, p, meio)
	anoDaObra := lerAno(s, anoDoAutor, titulo, veiculo, p, livre, meio)
	url, numeroDOI, dataDeAcesso := lerCauda(s, cauda)
	var intervalo marca
	if m := achar(paginas, s, livre, meio); m != nil {
		intervalo = marca{m[2], m[3], CampoPaginas}
	}

	institucional := !strings.Contains(s[autores[0].inicio:autores[0].fim], ",")
	revisar = anoDaObra.ausente() ||
		tipo == Artigo && veiculo.ausente() ||
		tipo == Web && url.ausente() && numeroDOI.ausente() ||
		tipo == Web && institucional && p < meio
	return tipo, revisar, append(autores, titulo, veiculo, anoDaObra, intervalo, url, numeroDOI, dataDeAcesso)
}

// lerAutoria lê os autores a partir de p e devolve também o "(AAAA)" que os
// segue e o início do trecho seguinte; -1 se não há autoria reconhecível.
func lerAutoria(s string, p int) (autores []marca, anoDoAutor marca, seguinte int) {
	if m := achar(autorUnico, s, p, len(s)); m != nil && !autorPessoal.MatchString(s[p:]) {
		autores, p = []marca{{m[0], m[1], CampoAutor}}, m[1]
	} else {
		for {
			m := achar(autorPessoal, s, p, len(s))
			if m == nil || len(autores) == maximoAutores {
				return nil, marca{}, -1
			}
			autores, p = append(autores, marca{m[0], m[1], CampoAutor}), m[1]
			separador := achar(entreAutores, s, p, len(s))
			if separador == nil {
				break
			}
			p = separador[1]
		}
	}
	m := achar(depoisDeAutor, s, p, len(s))
	if m == nil {
		return nil, marca{}, -1
	}
	// A autoria termina em ponto ou no parêntese de "(org.)" ou "(AAAA)".
	if fim := m[5]; s[fim-1] != '.' && (fim == p || s[fim-1] != ')') {
		return nil, marca{}, -1
	}
	if m[2] >= 0 {
		anoDoAutor = marca{m[2], m[3], CampoAno}
	}
	return autores, anoDoAutor, m[1]
}

// lerFrase lê até o primeiro ".", "?" ou "!" seguido de espaço; só o ponto fica
// fora do valor. Devolve o início do trecho seguinte, ou -1.
func lerFrase(s string, p int, campo Campo) (frase marca, seguinte int) {
	fim := achar(fimDeFrase, s, p, len(s))
	if fim == nil || !inicioDeFrase.MatchString(s[p:]) {
		return marca{}, -1
	}
	ultimo := fim[0]
	if s[ultimo] != '.' {
		ultimo++
	}
	return marca{p, ultimo, campo}, fim[1]
}

// classificar decide o tipo por s[p:ate], o texto entre o título e a cauda.
// livre é a posição a partir da qual ano e páginas podem ser lidos.
func classificar(s string, p, ate int) (tipo Tipo, veiculo marca, livre int) {
	if achar(tese, s, p, ate) != nil {
		return Tese, marca{}, p
	}
	if m := achar(dentroDe, s, p, ate); m != nil {
		_, _, q := lerAutoria(s[:ate], m[1])
		if q < 0 {
			return Desconhecido, marca{}, p
		}
		veiculo, q = lerFrase(s[:ate], q, CampoVeiculo)
		if q < 0 || achar(edicaoImprenta, s, q, ate) == nil {
			return Desconhecido, marca{}, p
		}
		return Capitulo, veiculo, q
	}
	if m := achar(periodico, s, p, ate); m != nil {
		// Com vírgula pode ser "Revista, Local"; sem letra não é nome.
		if nome := s[m[2]:m[3]]; !strings.Contains(nome, ",") && strings.ContainsFunc(nome, unicode.IsLetter) {
			veiculo = marca{m[2], m[3], CampoVeiculo}
		}
		return Artigo, veiculo, m[3]
	}
	if achar(edicaoImprenta, s, p, ate) != nil {
		return Livro, marca{}, p
	}
	if disponivel.MatchString(s[ate:]) && !fimDeFrase.MatchString(s[p:ate]) {
		return Web, marca{}, p
	}
	return Desconhecido, marca{}, p
}

// lerAno só devolve o ano quando todos os candidatos têm o mesmo valor. O que
// está no título, ou antes de livre, conta como candidato mas não é escolhido.
func lerAno(s string, doAutor, titulo, veiculo marca, p, livre, ate int) marca {
	escolhido := doAutor
	var valores []string
	if !doAutor.ausente() {
		valores = append(valores, s[doAutor.inicio:doAutor.fim])
	}
	for _, m := range anoNoTitulo.FindAllStringSubmatch(s[titulo.inicio:titulo.fim], -1) {
		valores = append(valores, m[1])
	}
	for _, m := range anoSolto.FindAllStringSubmatchIndex(s[p:ate], -1) {
		inicio, fim := p+m[2], p+m[3]
		if m[2] < 0 || veiculo.inicio <= inicio && inicio < veiculo.fim {
			continue
		}
		valores = append(valores, s[inicio:fim])
		if escolhido.ausente() && inicio >= livre {
			escolhido = marca{inicio, fim, CampoAno}
		}
	}
	if len(slices.Compact(valores)) != 1 {
		return marca{}
	}
	return escolhido
}

func lerCauda(s string, p int) (url, numeroDOI, dataDeAcesso marca) {
	inicioURL, fimURL := len(s), len(s)
	if m := achar(endereco, s, p, len(s)); m != nil && !enderecoDOI.MatchString(s[m[2]:m[3]]) {
		inicioURL, fimURL = m[2], m[2]+len(semPontuacaoFinal(s[m[2]:m[3]]))
		url = marca{inicioURL, fimURL, CampoURL}
	}
	// O DOI é procurado fora da URL, que pode conter um no caminho.
	m := achar(doi, s, p, inicioURL)
	if m == nil {
		m = achar(doi, s, fimURL, len(s))
	}
	if m != nil {
		if valor := semPontuacaoFinal(s[m[0]:m[1]]); !strings.HasSuffix(valor, "/") {
			numeroDOI = marca{m[0], m[0] + len(valor), CampoDOI}
		}
	}
	if m := achar(acesso, s, p, len(s)); m != nil {
		dataDeAcesso = marca{m[2], m[3], CampoAcesso}
	}
	return url, numeroDOI, dataDeAcesso
}

// semPontuacaoFinal preserva o parêntese que fecha outro do próprio endereço.
func semPontuacaoFinal(valor string) string {
	const pontuacao = `.,;:!?'"’”»<>]`
	valor = strings.TrimRight(valor, pontuacao)
	for strings.HasSuffix(valor, ")") && strings.Count(valor, ")") > strings.Count(valor, "(") {
		valor = strings.TrimRight(valor[:len(valor)-1], pontuacao)
	}
	return valor
}

// Citacao é uma chamada no texto: sobrenome do primeiro autor e ano (4 dígitos).
type Citacao struct {
	Sobrenome, Ano string
}

// Cruzar devolve os índices das citações sem referência e das referências não
// citadas. Uma citação casa com toda referência de mesmo autor e ano.
//
// ponytail: ainda percorre, por citação, as referências do mesmo ano; quem chama
// limita as quantidades.
func Cruzar(citacoes []Citacao, referencias []Referencia) (semReferencia, naoCitadas []int) {
	zonas := make([]string, len(referencias))
	porAno := map[string][]int{}
	for i, r := range referencias {
		texto := r.Texto()
		zonas[i] = zonaDeAutoria(r, texto)
		for _, a := range anosDaReferencia(r, texto) {
			porAno[a] = append(porAno[a], i)
		}
	}
	// "da Silva" e "de Silva" são o mesmo nome: cada nome é procurado uma vez.
	porNome := map[string][]int{}
	for i, c := range citacoes {
		nome := sobrenomeNormalizado(c.Sobrenome)
		porNome[nome] = append(porNome[nome], i)
	}
	indice := indexar(zonas)
	achadas := make([]bool, len(citacoes))
	citadas := make([]bool, len(referencias))
	for nome, doNome := range porNome {
		casa := indice.comPalavra(nome)
		for _, i := range doNome {
			for _, j := range porAno[citacoes[i].Ano] {
				if casa[j] {
					achadas[i], citadas[j] = true, true
				}
			}
		}
	}
	for i, achada := range achadas {
		if !achada {
			semReferencia = append(semReferencia, i)
		}
	}
	for i, citada := range citadas {
		if !citada {
			naoCitadas = append(naoCitadas, i)
		}
	}
	return semReferencia, naoCitadas
}

// autoresPessoais devolve os autores "SOBRENOME, Nome"; nil se o autor é
// institucional, traços ou ausente.
func autoresPessoais(r Referencia) []string {
	autores := r.Valores(CampoAutor)
	if len(autores) == 0 || !strings.Contains(autores[0], ",") {
		return nil
	}
	return autores
}

// zonaDeAutoria é onde o sobrenome citado é procurado: os autores pessoais ou,
// sem eles, o começo do texto.
func zonaDeAutoria(r Referencia, texto string) string {
	if autores := autoresPessoais(r); autores != nil {
		texto = strings.Join(autores, "; ")
	}
	runes := 0
	for i := range texto {
		if runes == maximoZona {
			texto = texto[:i]
			break
		}
		runes++
	}
	return normalizar(texto)
}

// anosDaReferencia devolve o ano da obra ou, sem ele, todo ano do texto, sem
// repetir. Autor institucional também usa o texto todo: a citação costuma
// trazer o ano do título ("Constituição de 1988"), não o da edição.
func anosDaReferencia(r Referencia, texto string) []string {
	if valores := r.Valores(CampoAno); len(valores) > 0 && autoresPessoais(r) != nil {
		if len(valores[0]) < 4 {
			return nil
		}
		return []string{valores[0][:4]}
	}
	var anos []string
	vistos := map[string]bool{}
	digito := func(b byte) bool { return '0' <= b && b <= '9' }
	for i := 0; i+4 <= len(texto); i++ {
		a := texto[i : i+4]
		if (a[:2] == "19" || a[:2] == "20") && digito(a[2]) && digito(a[3]) && !vistos[a] {
			vistos[a] = true
			anos = append(anos, a)
		}
	}
	return anos
}

// sobrenomeNormalizado tira as partículas iniciais: "DE SOUZA" vira "SOUZA".
func sobrenomeNormalizado(sobrenome string) string {
	if utf8.RuneCountInString(sobrenome) > maximoZona {
		return ""
	}
	return particulasIniciais.ReplaceAllString(normalizar(sobrenome), "")
}

func normalizar(texto string) string {
	return strings.ToUpper(strings.Join(strings.Fields(texto), " "))
}

// Bytes que não ocorrem em UTF-8, logo nunca vêm do documento.
const (
	fimDeZona = 0xFE
	fronteira = 0xFF
)

// indiceDeZonas procura um nome em todas as zonas de uma vez. Procurar zona a
// zona custava dezenas de segundos com nomes que quase casam.
type indiceDeZonas struct {
	dados   []byte
	inicios []int
	sufixos *suffixarray.Index
}

func indexar(zonas []string) indiceDeZonas {
	indice := indiceDeZonas{dados: []byte{fimDeZona}, inicios: make([]int, len(zonas))}
	for i, zona := range zonas {
		indice.inicios[i] = len(indice.dados)
		indice.dados = append(demarcar(indice.dados, zona), fimDeZona)
	}
	indice.sufixos = suffixarray.New(indice.dados)
	return indice
}

// comPalavra diz, por zona, se ela contém a palavra inteira: "REIS" não casa
// dentro de "FREITAS". Espera o nome já normalizado.
func (z indiceDeZonas) comPalavra(nome string) []bool {
	contem := make([]bool, len(z.inicios))
	procurado := demarcar(nil, nome)
	for _, p := range z.sufixos.Lookup(procurado, -1) {
		// Só sobra fronteira colada quando o nome começa ou termina em não letra.
		if z.dados[p-1] == fronteira || z.dados[p+len(procurado)] == fronteira {
			continue
		}
		zona, exata := slices.BinarySearch(z.inicios, p)
		if !exata {
			zona--
		}
		contem[zona] = true
	}
	return contem
}

// demarcar copia o texto para destino com uma fronteira antes e depois de cada
// sequência de letras.
func demarcar(destino []byte, texto string) []byte {
	naPalavra := false
	for _, r := range texto {
		if unicode.IsLetter(r) != naPalavra {
			naPalavra = !naPalavra
			destino = append(destino, fronteira)
		}
		destino = utf8.AppendRune(destino, r)
	}
	if naPalavra {
		destino = append(destino, fronteira)
	}
	return destino
}
