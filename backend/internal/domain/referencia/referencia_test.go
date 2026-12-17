package referencia_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/daniel-halos/formatador/internal/domain/referencia"
)

// fixture é uma entrada sintética e o que se espera dela. Campo vazio significa
// que Valores tem de devolver nil: nada é inventado. Tipo Desconhecido exige a
// entrada inteira em um único segmento literal.
type fixture struct {
	nome, entrada string
	tipo          referencia.Tipo
	revisar       bool
	autor         []string
	titulo        string
	veiculo       string
	ano           string
	paginas       string
	doi           string
	url           string
	acesso        string
}

const (
	webSemAno   = "IBGE. Solo urbano. Disponível em: https://exemplo.org/2019. Acesso em: 10 maio 2023."
	doisAnos    = "SILVA, A. Solo. 2. ed. São Paulo: Atlas, 2003. Original de 1933."
	anoNoTitulo = "FREUD, S. A interpretação dos sonhos (1900). Porto Alegre: Alfa, 2013."
	foraDaABNT  = "Silva, A. (2020). Um estudo. Revista, 1(2), 3-4."
)

// fixtures reúne as entradas de F4-1 a F4-3 e F4-4c. A primeira é a de F4-1a.
func fixtures() []fixture {
	silva, barth := []string{"SILVA, A."}, []string{"BARTH, O. M."}
	const artigo, livro, web = referencia.Artigo, referencia.Livro, referencia.Web

	lista := []fixture{
		{nome: "F4-1a artigo completo", entrada: "SILVA, A.; SOUZA, B. Um estudo. Revista Alfa, v. 2012, n. 1, p. 1990-2010, 2020. DOI: 10.1234/abc.2019.5. Disponível em: https://exemplo.org/2018/a. Acesso em: 10 maio 2023.",
			tipo: artigo, autor: []string{"SILVA, A.", "SOUZA, B."}, titulo: "Um estudo", veiculo: "Revista Alfa", ano: "2020", paginas: "1990-2010", doi: "10.1234/abc.2019.5", url: "https://exemplo.org/2018/a", acesso: "10 maio 2023"},
		{nome: "F4-1b livro com edição", entrada: "SILVA, A. Solo urbano: teoria. 2. ed. São Paulo: Atlas, 2010. 120 p.",
			tipo: livro, autor: silva, titulo: "Solo urbano: teoria", ano: "2010"},
		{nome: "F4-1c capítulo", entrada: "SILVA, A. Solo urbano. In: SOUZA, B. (org.). Cidades e clima. São Paulo: Atlas, 2018. p. 10-20.",
			tipo: referencia.Capitulo, autor: silva, titulo: "Solo urbano", veiculo: "Cidades e clima", ano: "2018", paginas: "10-20"},
		{nome: "F4-1f só volume", entrada: "BARTH, O. M. Outro estudo. Scientia, v. 61, 2004.",
			tipo: artigo, autor: barth, titulo: "Outro estudo", veiculo: "Scientia", ano: "2004"},
		{nome: "F4-1f só número", entrada: "BARTH, O. M. Outro estudo. Scientia, n. 5, 2004.",
			tipo: artigo, autor: barth, titulo: "Outro estudo", veiculo: "Scientia", ano: "2004"},
		{nome: "F4-1f título com pergunta", entrada: "BARTH, O. M. O que é solo? Scientia, v. 61, 2004.",
			tipo: artigo, autor: barth, titulo: "O que é solo?", veiculo: "Scientia", ano: "2004"},
		{nome: "F4-1h endereço doi.org vira só DOI", entrada: "SILVA, A. Solo urbano. Portal Alfa, 2021. Disponível em: https://doi.org/10.1234/x.9.",
			tipo: web, autor: silva, titulo: "Solo urbano", ano: "2021", doi: "10.1234/x.9"},
		{nome: "F4-1i cauda com endereço doi.org", entrada: "SILVA, A. Solo. Revista, v. 1, 2020. https://doi.org/10.1234/x.2019",
			tipo: artigo, autor: silva, titulo: "Solo", veiculo: "Revista", ano: "2020", doi: "10.1234/x.2019"},
		{nome: "F4-1i cauda com doi minúsculo", entrada: "SILVA, A. Solo. Revista, v. 1, 2020. doi: 10.1234/x.9.",
			tipo: artigo, autor: silva, titulo: "Solo", veiculo: "Revista", ano: "2020", doi: "10.1234/x.9"},
		{nome: "F4-1i acesso com mês abreviado", entrada: "SILVA, A. Solo. Portal, 2021. Disponível em: https://exemplo.org/a. Acesso em: 10 mai. 2023.",
			tipo: web, autor: silva, titulo: "Solo", ano: "2021", url: "https://exemplo.org/a", acesso: "10 mai. 2023"},
		{nome: "F4-1j título exclamativo", entrada: "SILVA, A. Solo vivo! Revista, v. 1, 2020.",
			tipo: artigo, autor: silva, titulo: "Solo vivo!", veiculo: "Revista", ano: "2020"},
		{nome: "F4-1j título começa por dígito", entrada: "SILVA, A. 1964 e depois. Revista, v. 1, 2020.",
			tipo: artigo, autor: silva, titulo: "1964 e depois", veiculo: "Revista", ano: "2020"},
		{nome: "F4-1j título começa por aspas", entrada: "SILVA, A. “Solo” urbano. Revista, v. 1, 2020.",
			tipo: artigo, autor: silva, titulo: "“Solo” urbano", veiculo: "Revista", ano: "2020"},
		{nome: "F4-1j institucional com título em maiúsculas", entrada: "IBGE. SOLO URBANO. Revista, v. 1, 2020.",
			tipo: artigo, autor: []string{"IBGE"}, titulo: "SOLO URBANO", veiculo: "Revista", ano: "2020"},

		{nome: "F4-2f institucional por sigla", entrada: "IBGE. Solo urbano. São Paulo: Alfa, 2020.",
			tipo: livro, autor: []string{"IBGE"}, titulo: "Solo urbano", ano: "2020"},
		{nome: "F4-2f institucional com sigla entre parênteses", entrada: "INSTITUTO ALFA DE GEOGRAFIA (IAG). Solo urbano. São Paulo: Alfa, 2020.",
			tipo: livro, autor: []string{"INSTITUTO ALFA DE GEOGRAFIA (IAG)"}, titulo: "Solo urbano", ano: "2020"},

		{nome: "F4-3b artigo sem ano", entrada: "SILVA, A. O Brasil em 1964. Revista, v. 1, n. 2.",
			tipo: artigo, revisar: true, autor: silva, titulo: "O Brasil em 1964", veiculo: "Revista"},
		{nome: "F4-3b livro sem data", entrada: "SILVA, A. Solo urbano. São Paulo: Atlas, [s.d.].",
			tipo: livro, revisar: true, autor: silva, titulo: "Solo urbano"},
		{nome: "F4-3b web sem ano", entrada: webSemAno,
			tipo: web, revisar: true, autor: []string{"IBGE"}, titulo: "Solo urbano", url: "https://exemplo.org/2019", acesso: "10 maio 2023"},
		{nome: "F4-3c veículo ambíguo", entrada: "SILVA, A. Um estudo. Revista Alfa, São Paulo, v. 1, n. 2, p. 3-4, 2020.",
			tipo: artigo, revisar: true, autor: silva, titulo: "Um estudo", ano: "2020", paginas: "3-4"},
		{nome: "F4-3d ano solto no título não conta", entrada: "SILVA, A. O Brasil em 1964. Revista, v. 1, 2020.",
			tipo: artigo, autor: silva, titulo: "O Brasil em 1964", veiculo: "Revista", ano: "2020"},
		{nome: "F4-3d ano após o autor", entrada: "SILVA, A. (2020). Um estudo. Revista, v. 1, p. 3-4.",
			tipo: artigo, autor: silva, titulo: "Um estudo", veiculo: "Revista", ano: "2020", paginas: "3-4"},
		{nome: "F4-3d ano com sufixo", entrada: "SILVA, A. Um estudo. Revista, v. 1, 2020a.",
			tipo: artigo, autor: silva, titulo: "Um estudo", veiculo: "Revista", ano: "2020a"},
		{nome: "F4-3d dois anos distintos", entrada: doisAnos,
			tipo: livro, revisar: true, autor: silva, titulo: "Solo"},
		{nome: "F4-3e web sem endereço", entrada: "SILVA, A. Solo urbano. Portal Alfa, 2021. Disponível em: acervo do autor.",
			tipo: web, revisar: true, autor: silva, titulo: "Solo urbano", ano: "2021"},
		{nome: "F4-3f vazia", entrada: "", revisar: true},
		{nome: "F4-3f só espaço", entrada: "   ", revisar: true},
		{nome: "F4-3f bytes inválidos", entrada: "SILVA, A. Um \xff estudo. Revista, v. 1, 2020.", revisar: true},
		{nome: "F4-3g ano no veículo e no número", entrada: "SILVA, A. Solo. Revista 2000, v. 1, n. 2012, 2020.",
			tipo: artigo, autor: silva, titulo: "Solo", veiculo: "Revista 2000", ano: "2020"},
		{nome: "F4-3g ano do título difere do da imprenta", entrada: anoNoTitulo,
			tipo: livro, revisar: true, autor: []string{"FREUD, S."}, titulo: "A interpretação dos sonhos (1900)"},
		{nome: "F4-3g ano do título igual ao da imprenta", entrada: "SILVA, A. Solo (2010). São Paulo: Atlas, 2010.",
			tipo: livro, autor: silva, titulo: "Solo (2010)", ano: "2010"},
		{nome: "F4-3g ano só no título", entrada: "SILVA, A. Solo (2010). São Paulo: Atlas.",
			tipo: livro, revisar: true, autor: silva, titulo: "Solo (2010)"},
		{nome: "F4-3g ISSN não é ano", entrada: "SILVA, A. Solo. Revista Alfa, v. 1, n. 2. ISSN 1984-2201.",
			tipo: artigo, revisar: true, autor: silva, titulo: "Solo", veiculo: "Revista Alfa"},
		{nome: "F4-3g ISSN com X não disputa o ano", entrada: "SILVA, A. Solo. Revista Alfa, v. 1, 2020. ISSN 1984-220X.",
			tipo: artigo, autor: silva, titulo: "Solo", veiculo: "Revista Alfa", ano: "2020"},
		{nome: "F4-3g intervalo de anos não é ISSN", entrada: "SILVA, A. Solo. Revista Alfa, v. 1, 2019-2020. Publicado em 2021.",
			tipo: artigo, revisar: true, autor: silva, titulo: "Solo", veiculo: "Revista Alfa"},
		{nome: "F4-3h imprenta sem ano com ponto", entrada: "SILVA, A. Solo. São Paulo: Atlas.",
			tipo: livro, revisar: true, autor: silva, titulo: "Solo"},
		{nome: "F4-3h imprenta sem ano até o fim", entrada: "SILVA, A. Solo. São Paulo: Atlas",
			tipo: livro, revisar: true, autor: silva, titulo: "Solo"},
		{nome: "F4-3h órgão subordinado", entrada: "BRASIL. Ministério da Saúde. Guia alimentar, 2014. Disponível em: https://exemplo.org",
			tipo: web, revisar: true, autor: []string{"BRASIL"}, titulo: "Ministério da Saúde", ano: "2014", url: "https://exemplo.org"},

		{nome: "F4-4c NBSP como separador", entrada: "SILVA, A. Um estudo. Revista, v. 1, 2020.",
			tipo: artigo, autor: []string{"SILVA, A."}, titulo: "Um estudo", veiculo: "Revista", ano: "2020"},
	}

	for _, papel := range []string{"(org.)", "(orgs.)", "(ed.)", "(coord.)"} {
		lista = append(lista, fixture{nome: "F4-1b livro " + papel, entrada: "SOUZA, B. " + papel + ". Cidades e clima. Brasília, DF: Alfa, 2018.",
			tipo: livro, autor: []string{"SOUZA, B."}, titulo: "Cidades e clima", ano: "2018"})
	}
	for _, grau := range []string{"Tese (Doutorado em Geografia)", "Dissertação (Mestrado em Geografia)"} {
		lista = append(lista, fixture{nome: "F4-1d " + grau, entrada: "SILVA, A. Solo urbano. 2019. 120 f. " + grau + " – Universidade Alfa, São Paulo, 2019.",
			tipo: referencia.Tese, autor: silva, titulo: "Solo urbano", ano: "2019"})
	}
	for _, endereco := range []string{"<https://exemplo.org/solo>", "http://exemplo.org/solo", "www.exemplo.org/solo"} {
		lista = append(lista, fixture{nome: "F4-1e web " + endereco, entrada: "SILVA, A. Solo urbano. Portal Alfa, 2021. Disponível em: " + endereco + ". Acesso em: 10 de maio de 2023.",
			tipo: web, autor: silva, titulo: "Solo urbano", ano: "2021", url: strings.Trim(endereco, "<>"), acesso: "10 de maio de 2023"})
	}
	for _, paginas := range []string{"10-20", "10–20", "10—20", "7"} {
		lista = append(lista, fixture{nome: "F4-1g páginas " + paginas, entrada: "SILVA, A. Um estudo. Revista, v. 1, p. " + paginas + ", 2020.",
			tipo: artigo, autor: silva, titulo: "Um estudo", veiculo: "Revista", ano: "2020", paginas: paginas})
	}
	for _, caso := range []struct {
		nome, escrito string
		autor         []string
	}{
		{"F4-2a partícula de", "SOUZA, J. de.", []string{"SOUZA, J. de"}},
		{"F4-2b partícula da", "SILVA, Maria da.", []string{"SILVA, Maria da"}},
		{"F4-2c partícula dos", "DOS SANTOS, J.", []string{"DOS SANTOS, J."}},
		{"F4-2d partícula van", "van DIJK, T. A.", []string{"van DIJK, T. A."}},
		{"F4-2e partícula do", "ALFA, J. do.", []string{"ALFA, J. do"}},
		{"F4-2e partícula das", "ALFA, J. das.", []string{"ALFA, J. das"}},
		{"F4-2e partícula von", "ALFA, J. von.", []string{"ALFA, J. von"}},
		{"F4-2e partícula der", "ALFA, J. der.", []string{"ALFA, J. der"}},
		{"F4-2g et al. após inicial", "SILVA, A. et al.", silva},
		{"F4-2g et al. após nome completo", "SILVA, João et al.", []string{"SILVA, João"}},
		{"F4-2h vários autores", "SILVA, A.; SOUZA, B. C.; DIAS, D.", []string{"SILVA, A.", "SOUZA, B. C.", "DIAS, D."}},
		{"F4-2i hífen no sobrenome", "SILVA-SANTOS, J.", []string{"SILVA-SANTOS, J."}},
		{"F4-2i sobrenome duplo", "GARCÍA MÁRQUEZ, G.", []string{"GARCÍA MÁRQUEZ, G."}},
		{"F4-2i apóstrofo reto", "D'ÁVILA, R.", []string{"D'ÁVILA, R."}},
		{"F4-2i apóstrofo curvo", "D’ÁVILA, R.", []string{"D’ÁVILA, R."}},
		{"F4-2i iniciais com hífen", "SARTRE, J.-P.", []string{"SARTRE, J.-P."}},
		{"F4-2i iniciais juntas", "SILVA, A.B.", []string{"SILVA, A.B."}},
		{"F4-2i nome completo e inicial", "OLIVEIRA, João B.", []string{"OLIVEIRA, João B."}},
		{"F4-2i sobrenome com JÚNIOR", "SILVA JÚNIOR, A.", []string{"SILVA JÚNIOR, A."}},
		{"F4-2i nome completo composto", "OLIVEIRA, Maria José.", []string{"OLIVEIRA, Maria José"}},
	} {
		lista = append(lista, fixture{nome: caso.nome, entrada: caso.escrito + " Solo urbano. Revista, v. 1, 2020.",
			tipo: artigo, autor: caso.autor, titulo: "Solo urbano", veiculo: "Revista", ano: "2020"})
	}
	for _, entrada := range []string{
		"Anotação solta do autor, sem formato de referência",
		foraDaABNT,
		"SILVA, A. Um estudo. v. 1, 2020.",
		"SILVA, A. O caso. Uma história. Revista, v. 1, 2020.",
		"SILVA, A. E. coli no solo. Revista, v. 1, 2020.",
		"SILVA, A. Um estudo. Espaço: revista alfa, v. 1, 2020.",
	} {
		lista = append(lista, fixture{nome: "F4-3a não parseável " + entrada, entrada: entrada, revisar: true})
	}
	return lista
}

// conferirInvariantes vale para qualquer entrada (C1). A igualdade byte a byte
// implica a igualdade de runes e que todo valor é subcadeia da entrada.
func conferirInvariantes(t *testing.T, entrada string, r referencia.Referencia) {
	t.Helper()
	if r.Texto() != entrada {
		t.Fatalf("texto não preservado: obtido %.120q, esperava %.120q", r.Texto(), entrada)
	}
	vistos := map[referencia.Campo]bool{}
	for i, s := range r.Segmentos {
		if s.Texto == "" {
			t.Errorf("segmento %d (%q) vazio", i, s.Campo)
		}
		if utf8.ValidString(entrada) && !utf8.ValidString(s.Texto) {
			t.Errorf("segmento %d (%q) corta um caractere", i, s.Campo)
		}
		if vistos[s.Campo] && s.Campo != referencia.CampoLiteral && s.Campo != referencia.CampoAutor {
			t.Errorf("campo %q repetido", s.Campo)
		}
		vistos[s.Campo] = true
	}
	if r.Tipo == referencia.Desconhecido && (!r.Revisar || len(r.Segmentos) > 1) {
		t.Errorf("desconhecida deve ser literal e revisável: revisar=%v, %d segmentos", r.Revisar, len(r.Segmentos))
	}
}

func conferirFixture(t *testing.T, f fixture, r referencia.Referencia) {
	t.Helper()
	if r.Tipo != f.tipo || r.Revisar != f.revisar {
		t.Errorf("tipo=%q revisar=%v, esperava tipo=%q revisar=%v", r.Tipo, r.Revisar, f.tipo, f.revisar)
	}
	um := func(valor string) []string {
		if valor == "" {
			return nil
		}
		return []string{valor}
	}
	for _, c := range []struct {
		campo    referencia.Campo
		esperado []string
	}{
		{referencia.CampoAutor, f.autor},
		{referencia.CampoTitulo, um(f.titulo)},
		{referencia.CampoVeiculo, um(f.veiculo)},
		{referencia.CampoAno, um(f.ano)},
		{referencia.CampoPaginas, um(f.paginas)},
		{referencia.CampoDOI, um(f.doi)},
		{referencia.CampoURL, um(f.url)},
		{referencia.CampoAcesso, um(f.acesso)},
	} {
		if obtido := r.Valores(c.campo); !reflect.DeepEqual(obtido, c.esperado) {
			t.Errorf("%s: obtido %#v, esperava %#v", c.campo, obtido, c.esperado)
		}
	}
}

func TestAnalisar(t *testing.T) {
	for _, f := range fixtures() {
		t.Run(f.nome, func(t *testing.T) {
			r := referencia.Analisar(f.entrada)
			conferirInvariantes(t, f.entrada, r)
			conferirFixture(t, f, r)
			if f.tipo == referencia.Desconhecido && f.entrada != "" {
				literal := []referencia.Segmento{{Campo: referencia.CampoLiteral, Texto: f.entrada}}
				if !reflect.DeepEqual(r.Segmentos, literal) {
					t.Errorf("esperava a entrada em um único segmento literal: %+v", r.Segmentos)
				}
			}
			for _, s := range r.Segmentos {
				if s.Campo != referencia.CampoLiteral && strings.Contains(s.Texto, "et al") {
					t.Errorf("'et al.' só pode ficar em segmento literal, está em %q", s.Campo)
				}
			}
		})
	}
}

// As fixtures já passam por conferirInvariantes em TestAnalisar; aqui ficam as
// entradas que só F4-4a exige.
func TestAnalisarPreservaEntrada(t *testing.T) {
	t.Run("F4-4a espaços nas pontas não mudam os campos", func(t *testing.T) {
		f := fixtures()[0]
		f.entrada = "  " + f.entrada + "\t\n "
		r := referencia.Analisar(f.entrada)
		conferirInvariantes(t, f.entrada, r)
		conferirFixture(t, f, r)
	})
	t.Run("F4-4a acento decomposto e emoji", func(t *testing.T) {
		entrada := "SILVA, A. A água e o solo \U0001F331. Revista, v. 1, 2020."
		conferirInvariantes(t, entrada, referencia.Analisar(entrada))
	})
}

// F4-4b: as sementes rodam em todo go test.
func FuzzAnalisar(f *testing.F) {
	for _, caso := range fixtures() {
		f.Add(caso.entrada)
	}
	for _, semente := range []string{
		"", "(", "In:", "______.", "\xff\xfe\xc3",
		"SILVA, A. Solo " + strings.Repeat("ɐ", 50) + ". Alfa, 2020. doi: 10.1234/x",
	} {
		f.Add(semente)
	}
	f.Fuzz(func(t *testing.T, entrada string) {
		conferirInvariantes(t, entrada, referencia.Analisar(entrada))
	})
}

// par é {sobrenome, ano}.
type par = [2]string

func conferirCruzamento(t *testing.T, pares []par, referencias []referencia.Referencia, sem, nao []int) {
	t.Helper()
	var citacoes []referencia.Citacao
	for _, p := range pares {
		citacoes = append(citacoes, referencia.Citacao{Sobrenome: p[0], Ano: p[1]})
	}
	// DeepEqual separa nil de slice vazio: sem itens, o contrato pede nil.
	if s, n := referencia.Cruzar(citacoes, referencias); !reflect.DeepEqual(s, sem) || !reflect.DeepEqual(n, nao) {
		t.Errorf("semReferencia=%#v naoCitadas=%#v, esperava %#v e %#v", s, n, sem, nao)
	}
}

func TestCruzar(t *testing.T) {
	const (
		brasil    = "SILVA, A. O Brasil em 1964. Revista, v. 1, 2020."
		estudo    = "SILVA, A. Um estudo. Revista, v. 1, 2020."
		comSigla  = "INSTITUTO ALFA DE GEOGRAFIA (IAG). Solo. São Paulo: Beta, 2020."
		instituto = "INSTITUTO ALFA DE GEOGRAFIA"
	)
	type caso struct {
		nome     string
		citacoes []par
		entradas []string
		sem, nao []int
	}
	casos := []caso{
		{"F4-5a REIS não casa com FREITAS", []par{{"REIS", "2020"}, {"FREITAS", "2020"}},
			[]string{"FREITAS, A. Um estudo. Revista, v. 1, 2020.", "DÓREA, M. C. Perfil. Acta, v. 24, 2010."}, []int{0}, []int{1}},
		{"F4-5b autor e ano casam", []par{{"SILVA", "2020"}}, []string{brasil}, nil, nil},
		{"F4-5b só o autor casa", []par{{"SILVA", "1964"}}, []string{brasil}, []int{0}, []int{0}},
		{"F4-5b só o ano casa", []par{{"BRASIL", "2020"}}, []string{brasil}, []int{0}, []int{0}},
		{"F4-5c DER institucional", []par{{"DER", "2020"}}, []string{"DER. Solo. São Paulo: Alfa, 2020."}, nil, nil},
		{"F4-5d sigla entre parênteses", []par{{"IAG", "2020"}}, []string{comSigla}, nil, nil},
		{"F4-5d nome por extenso", []par{{instituto, "2020"}}, []string{comSigla}, nil, nil},
		{"F4-5d sigla na editora", []par{{"IAG", "2020"}}, []string{instituto + ". Solo. São Paulo: IAG, 2020."}, nil, nil},
		{"F4-5d sigla não é expandida", []par{{instituto, "2020"}}, []string{"IAG. Solo. São Paulo: Beta, 2020."}, []int{0}, []int{0}},
		{"F4-5f traços não herdam o autor", []par{{"SILVA", "2020"}, {"SILVA", "2021"}},
			[]string{estudo, "______. Outro estudo. Revista, v. 2, 2021."}, []int{1}, []int{1}},
		{"F4-5f traços seguidos de órgão", []par{{"MINISTÉRIO DA SAÚDE", "2014"}},
			[]string{"______. Ministério da Saúde. Guia. Brasília: MS, 2014."}, nil, nil},
		{"F4-5g sufixos contam como citados", []par{{"SILVA", "2020"}},
			[]string{"SILVA, A. Um estudo. Revista, v. 1, 2020a.", "SILVA, A. Um estudo. Revista, v. 1, 2020b."}, nil, nil},
		{"F4-5h tudo vazio", nil, nil, nil, nil},
		{"F4-5h sem citações", nil, []string{estudo}, nil, []int{0}},
		{"F4-5h sem referências", []par{{"SILVA", "2020"}}, nil, []int{0}, nil},
		{"F4-5h sobrenome vazio", []par{{"", "2020"}}, []string{estudo}, []int{0}, []int{0}},
		{"F4-5k autor além de 200 runes", []par{{"ZETA", "2020"}},
			[]string{strings.Repeat("SILVA, A.; ", 25) + "ZETA, Z. Solo. Revista, v. 1, 2020."}, []int{0}, []int{0}},
		{"F4-5k literal além de 200 runes", []par{{"ZETA", "2020"}},
			[]string{strings.Repeat("x", 210) + " ZETA 2020"}, []int{0}, []int{0}},
	}
	for _, p := range [][2]string{
		{"Silva", "SILVA, A."},
		{"SOUZA", "SILVA, A.; SOUZA, B."},
		{"DE SOUZA", "SOUZA, J. de."},
		{"SOUZA", "DE SOUZA, J."},
		{"VAN DER BERG", "BERG, J."},
		{"SILVA", "SILVA JÚNIOR, A."},
		{"SILVA JÚNIOR", "SILVA JÚNIOR, A."},
		{"SOUZA NETO", "SOUZA NETO, A."},
	} {
		casos = append(casos, caso{nome: "F4-5c " + p[0] + " x " + p[1], citacoes: []par{{p[0], "2020"}},
			entradas: []string{p[1] + " Um estudo. Revista, v. 1, 2020."}})
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			var referencias []referencia.Referencia
			for _, entrada := range c.entradas {
				referencias = append(referencias, referencia.Analisar(entrada))
			}
			conferirCruzamento(t, c.citacoes, referencias, c.sem, c.nao)
		})
	}

	t.Run("F4-5f traços são o valor do autor", func(t *testing.T) {
		r := referencia.Analisar("______. Outro estudo. Revista, v. 2, 2021.")
		if autor := r.Valores(referencia.CampoAutor); !reflect.DeepEqual(autor, []string{"______"}) {
			t.Errorf("autor %#v", autor)
		}
	})
	t.Run("F4-5h ano curto montado à mão", func(t *testing.T) {
		curta := referencia.Referencia{Tipo: referencia.Artigo, Segmentos: []referencia.Segmento{
			{Campo: referencia.CampoAutor, Texto: "SILVA, A."}, {Campo: referencia.CampoAno, Texto: "20"},
		}}
		conferirCruzamento(t, []par{{"SILVA", "2020"}}, []referencia.Referencia{curta}, []int{0}, []int{0})
	})
}

// F4-5e: dúvida do parser não pode virar falsa "referência não citada".
func TestCruzarReferenciaARevisar(t *testing.T) {
	for _, c := range []struct{ sobrenome, ano, entrada string }{
		{"SILVA", "2020", foraDaABNT},
		{"SILVA", "1933", doisAnos},
		{"SILVA", "2003", doisAnos},
		{"IBGE", "2023", webSemAno},
		{"FREUD", "1900", anoNoTitulo},
	} {
		t.Run("F4-5e "+c.sobrenome+" "+c.ano, func(t *testing.T) {
			r := referencia.Analisar(c.entrada)
			if !r.Revisar {
				t.Fatal("pré-condição: a referência deve estar marcada para revisar")
			}
			conferirCruzamento(t, []par{{c.sobrenome, c.ano}}, []referencia.Referencia{r}, nil, nil)
		})
	}
}

// F4-5l: no autor institucional o ano citado costuma estar no título.
func TestCruzarAnoNoTituloInstitucional(t *testing.T) {
	for _, c := range []struct{ sobrenome, ano, entrada string }{
		{"BRASIL", "1988", "BRASIL. Constituição da República Federativa do Brasil de 1988. Brasília, DF: Presidência da República, 2016."},
		{"BRASIL", "2016", "BRASIL. Constituição da República Federativa do Brasil de 1988. Brasília, DF: Presidência da República, 2016."},
		{"IBGE", "2010", "IBGE. Censo demográfico 2010. Rio de Janeiro: IBGE, 2012."},
	} {
		t.Run(c.sobrenome+" "+c.ano, func(t *testing.T) {
			conferirCruzamento(t, []par{{c.sobrenome, c.ano}}, []referencia.Referencia{referencia.Analisar(c.entrada)}, nil, nil)
		})
	}
}

// F4-6g: texto acima do teto do parser também passa por Cruzar; a memória não
// pode crescer com o número de anos repetidos.
func TestCruzarMemoriaComAnosRepetidos(t *testing.T) {
	entrada := strings.Repeat("2020 ", 1<<20)
	r := []referencia.Referencia{referencia.Analisar(entrada)}
	var antes, depois runtime.MemStats
	runtime.ReadMemStats(&antes)
	referencia.Cruzar([]referencia.Citacao{{Sobrenome: "SILVA", Ano: "2020"}}, r)
	runtime.ReadMemStats(&depois)
	if usados := depois.TotalAlloc - antes.TotalAlloc; usados > uint64(4*len(entrada)) {
		t.Fatalf("Cruzar alocou %d bytes para uma entrada de %d", usados, len(entrada))
	}
}

func TestAnalisarTetoDeBytes(t *testing.T) {
	const inicio, fim = "SILVA, A. S", ". Revista, v. 1, 2020."
	for _, c := range []struct {
		nome    string
		tamanho int
		tipo    referencia.Tipo
		revisar bool
	}{
		{"F4-6a no teto", 4096, referencia.Artigo, false},
		{"F4-6a acima do teto", 4097, referencia.Desconhecido, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			entrada := inicio + strings.Repeat("o", c.tamanho-len(inicio)-len(fim)) + fim
			r := referencia.Analisar(entrada)
			conferirInvariantes(t, entrada, r)
			if r.Tipo != c.tipo || r.Revisar != c.revisar {
				t.Errorf("tipo=%q revisar=%v, esperava %q e %v", r.Tipo, r.Revisar, c.tipo, c.revisar)
			}
		})
	}
}

func TestAnalisarTetoDeAutores(t *testing.T) {
	for _, c := range []struct {
		nome                string
		escritos, extraidos int
		tipo                referencia.Tipo
		revisar             bool
	}{
		{"F4-6e no teto", 100, 100, referencia.Artigo, false},
		{"F4-6e acima do teto", 101, 0, referencia.Desconhecido, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			entrada := strings.Repeat("A, A.; ", c.escritos-1) + "A, A. Solo. Revista, v. 1, 2020."
			r := referencia.Analisar(entrada)
			conferirInvariantes(t, entrada, r)
			if n := len(r.Valores(referencia.CampoAutor)); n != c.extraidos || r.Tipo != c.tipo || r.Revisar != c.revisar {
				t.Errorf("%d autores, tipo=%q revisar=%v; esperava %d, %q e %v", n, r.Tipo, r.Revisar, c.extraidos, c.tipo, c.revisar)
			}
		})
	}
}

func TestAnalisarEntradaPatologica(t *testing.T) {
	for nome, entrada := range map[string]string{
		"F4-6b autores sem fim":     strings.Repeat("SILVA, A.; ", 372),
		"F4-6b iniciais sem fim":    strings.Repeat("A. ", 1365),
		"F4-6b parênteses":          strings.Repeat("(", 4096),
		"F4-6b nome longo":          "SILVA, " + strings.Repeat("A", 4000),
		"F4-6b 10 MiB além do teto": strings.Repeat("x", 10<<20),
	} {
		t.Run(nome, func(t *testing.T) {
			inicio := time.Now()
			r := referencia.Analisar(entrada)
			if gasto := time.Since(inicio); !testing.Short() && gasto >= time.Second {
				t.Errorf("levou %v, o limite é 1 s", gasto)
			}
			conferirInvariantes(t, entrada, r)
		})
	}
}

func TestAnalisarCustoRepetido(t *testing.T) {
	if testing.Short() {
		t.Skip("F4-6f mede tempo")
	}
	for nome, entrada := range map[string]string{
		"F4-6f autores":           strings.Repeat("SILVA, A.; ", 372),
		"F4-6f minúsculas":        strings.Repeat("a; ", 1365),
		"F4-6f In: repetido":      "SILVA, A. " + strings.Repeat("In: ", 1000),
		"F4-6f páginas repetidas": "SILVA, A. Solo. " + strings.Repeat("p. 2020 ", 500),
	} {
		t.Run(nome, func(t *testing.T) {
			inicio := time.Now()
			for range 500 {
				referencia.Analisar(entrada)
			}
			// Folgado: com -race a análise custa cerca de 10 vezes mais (0,5 s a 5,5 s).
			if gasto := time.Since(inicio); gasto >= 15*time.Second {
				t.Errorf("500 análises levaram %v, o limite é 15 s", gasto)
			}
		})
	}
}

func TestCruzarCustoNoTeto(t *testing.T) {
	if testing.Short() {
		t.Skip("F4-6c mede tempo")
	}
	const n = 5000
	citacoes := make([]referencia.Citacao, n)
	for i := range citacoes {
		sufixo := string([]byte{byte('A' + i%26), byte('A' + i/26%26), byte('A' + i/676%26)})
		citacoes[i] = referencia.Citacao{Sobrenome: "ÇÃ" + sufixo, Ano: "2020"}
	}
	referencias := slices.Repeat([]referencia.Referencia{referencia.Analisar(strings.Repeat("ã ", 1500) + "2020")}, n)

	inicio := time.Now()
	sem, nao := referencia.Cruzar(citacoes, referencias)
	if gasto := time.Since(inicio); gasto >= 10*time.Second {
		t.Errorf("F4-6c: levou %v, o limite é 10 s", gasto)
	}
	if len(sem) != n || len(nao) != n {
		t.Errorf("F4-6c: %d sem referência e %d não citadas, esperava %d e %d", len(sem), len(nao), n, n)
	}
}

// F4-7a: sem log, fmt, erro nem panic, o conteúdo do documento não tem por onde sair.
func TestPacoteNaoTemPorOndeVazar(t *testing.T) {
	arquivos, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	arquivos = slices.DeleteFunc(arquivos, func(a string) bool { return strings.HasSuffix(a, "_test.go") })
	if len(arquivos) == 0 {
		t.Fatal("nenhum arquivo de produção lido")
	}
	permitidos := []string{"index/suffixarray", "regexp", "slices", "strings", "unicode", "unicode/utf8"}
	for _, arquivo := range arquivos {
		arvore, err := parser.ParseFile(token.NewFileSet(), arquivo, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, importado := range arvore.Imports {
			if caminho, err := strconv.Unquote(importado.Path.Value); err != nil || !slices.Contains(permitidos, caminho) {
				t.Errorf("%s importa %s", arquivo, importado.Path.Value)
			}
		}
		ast.Inspect(arvore, func(no ast.Node) bool {
			if chamada, ok := no.(*ast.CallExpr); ok {
				if f, ok := ast.Unparen(chamada.Fun).(*ast.Ident); ok && slices.Contains([]string{"panic", "print", "println"}, f.Name) {
					t.Errorf("%s chama %s", arquivo, f.Name)
				}
			}
			return true
		})
	}
}
