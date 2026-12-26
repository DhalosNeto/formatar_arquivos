package referencia_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/daniel-halos/formatador/internal/domain/referencia"
)

const lei = "BRASIL. Lei nº 9.610, de 19 de fevereiro de 1998. Brasília, DF, 1998."

func conferirOrdem(t *testing.T, entradas []string, esperada []int) {
	t.Helper()
	if ordem := referencia.Ordenar(entradas); !slices.Equal(ordem, esperada) || (ordem == nil) != (esperada == nil) {
		t.Errorf("ordem %#v, esperava %#v", ordem, esperada)
	}
}

// Cada par está fora de ordem só por causa do termo que dá nome ao caso: sem
// ele, a comparação devolve [0 1].
func TestOrdenarChave(t *testing.T) {
	casos := []struct{ nome, primeiro, segundo string }{
		{"B1/acento", "AZEVEDO, A.", "ÁVILA, C."},
		{"B1/unicode.Mn", "AZEVEDO, A.", "A\u0301VILA, C."},
		{"B1/caixa", "VARGAS, A.", "van DIJK, T. A."},
		{"B1/apóstrofo reto", "D'ÁVILA, R.", "DANTAS, A."},
		{"B1/apóstrofo curvo", "DUARTE, A.", "D’ÁVILA, R."},
		{"B1/hífen", "SILVA PEREIRA, A.", "SILVA-ALVES, J."},
		{"B1/vírgula", "SILVA JÚNIOR, A.", "SILVA, P."},
	}
	// C2 pede todas as vogais acentuadas, ç, ñ e ý do Latin-1.
	for base, acentuadas := range map[string]string{"A": "ÀÁÂÃÄ", "E": "ÈÉÊË", "I": "ÌÍÎÏ", "O": "ÒÓÔÕÖ", "U": "ÙÚÛÜ", "C": "Ç", "N": "Ñ", "Y": "Ý"} {
		for _, letra := range acentuadas {
			casos = append(casos, struct{ nome, primeiro, segundo string }{
				"B1/letra " + string(letra), base + "Z, A.", string(letra) + "B, A."})
		}
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			const resto = " Solo. Revista, v. 1, 2020."
			conferirOrdem(t, []string{caso.primeiro + resto, caso.segundo + resto}, []int{1, 0})
		})
	}
	t.Run("B1/espaço nas pontas", func(t *testing.T) {
		conferirOrdem(t, []string{"SILVA, A. Solo. Revista, v. 1, 2020.", "\t SILVA, A. Clima. Revista, v. 1, 2020. "}, []int{1, 0})
	})
	t.Run("B1/espaços colapsados", func(t *testing.T) {
		conferirOrdem(t, []string{
			"SILVA, A. Solo. Revista, v. 1, 2020.",
			// Espaço rígido: sem colapsar, ordenaria depois do espaço comum.
			"SILVA,\u00a0A. Clima. Revista, v. 1, 2020.",
		}, []int{1, 0})
	})
}

func TestOrdenarEmpateELista(t *testing.T) {
	maiuscula, minuscula := "SILVA, A. SOLO. Revista, v. 1, 2020.", "SILVA, A. Solo. Revista, v. 1, 2020."
	t.Run("B2/empate", func(t *testing.T) { conferirOrdem(t, []string{maiuscula, minuscula}, []int{0, 1}) })
	t.Run("B2/empate invertido", func(t *testing.T) { conferirOrdem(t, []string{minuscula, maiuscula}, []int{0, 1}) })
	t.Run("B2/empate em lista longa", func(t *testing.T) {
		// Até 12 itens a ordenação instável da biblioteca se comporta como estável.
		var entradas []string
		var impares, pares []int
		for i := range 100 {
			if i%2 == 0 {
				entradas, pares = append(entradas, "SILVA, A. Solo. Revista, v. 1, 2020."), append(pares, i)
			} else {
				entradas, impares = append(entradas, "ALMEIDA, A. Solo. Revista, v. 1, 2020."), append(impares, i)
			}
		}
		conferirOrdem(t, entradas, append(impares, pares...))
	})
	t.Run("B2/nil", func(t *testing.T) { conferirOrdem(t, nil, nil) })
	t.Run("B2/índice de origem", func(t *testing.T) {
		// Com três, ordem[i] = origem difere da permutação inversa.
		conferirOrdem(t, []string{
			"SOUZA, B. Solo. Revista, v. 1, 2020.", "ALMEIDA, D. Clima. Revista, v. 2, 2021.", "BRITO, C. Água. Revista, v. 3, 2019.",
		}, []int{1, 2, 0})
	})
	t.Run("B4/entrada a revisar com autoria reconhecida", func(t *testing.T) {
		entradas := []string{"SILVA, A. Solo urbano. São Paulo: Atlas, [s.d.].", lei}
		for _, entrada := range entradas {
			if !referencia.Analisar(entrada).Revisar {
				t.Fatalf("pré-condição: %q deveria pedir revisão", entrada)
			}
		}
		conferirOrdem(t, entradas, []int{1, 0})
	})
}

func TestOrdenarDuvida(t *testing.T) {
	lista := func(x string) []string {
		return []string{"SOUZA, B. Solo. Revista, v. 1, 2020.", x, "ALMEIDA, D. Clima. Revista, v. 2, 2021."}
	}
	t.Run("B3/controle", func(t *testing.T) {
		conferirOrdem(t, lista("SILVA, A. Solo. Revista, v. 1, 2020."), []int{2, 1, 0})
	})
	for nome, x := range map[string]string{
		"B3/traços":         "______. Solo. São Paulo: Atlas, 2010.",
		"B3/[1]":            "[1] SILVA, A. Solo. Revista, v. 1, 2020.",
		"B3/1.":             "1. SILVA, A. Solo. Revista, v. 1, 2020.",
		"B3/continuação":    "Disponível em: https://exemplo.org/a. Acesso em: 10 maio 2023.",
		"B3/DOI":            "DOI: 10.1234/abc. Acesso em: 1 jan. 2020.",
		"B3/título":         "A HISTÓRIA do solo. São Paulo: Atlas, 2010.",
		"B3/longa":          "SILVA, A. " + strings.Repeat("x", 4096),
		"B3/UTF-8 inválido": "SILVA, A. \xff Solo.",
	} {
		t.Run(nome, func(t *testing.T) { conferirOrdem(t, lista(x), nil) })
	}
}

func TestReconhecidas(t *testing.T) {
	for _, caso := range []struct {
		nome, x   string
		esperado  bool
		ordenavel bool
	}{
		{"R1/ano", "SILVA, A. Solo. Revista, v. 1, 2020.", true, true},
		{"R1/data entre colchetes", "SILVA, A. Solo. São Paulo: Atlas, [200-].", true, true},
		{"R1/apêndice", "APÊNDICE A. Entrevista realizada em 2019.", false, true},
		{"R1/anexo", "ANEXO A. Mapa da área, 2019.", false, true},
		{"R1/institucional sem ano", "CAPES. Agradecemos a bolsa concedida.", false, true},
		{"R1/pessoal sem ano", "SILVA, Maria. Professora da UFU.", false, true},
		{"R1/traços", "______. Solo. São Paulo: Atlas, 2010.", false, false},
		{"R1/continuação", "Disponível em: https://exemplo.org/2019.", false, false},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			entradas := []string{lei, caso.x}
			// Separa a dúvida de Ordenar das condições próprias de Reconhecidas.
			if ordem := referencia.Ordenar(entradas); (ordem != nil) != caso.ordenavel {
				t.Errorf("Ordenar devolveu %v, esperava ordem: %v", ordem, caso.ordenavel)
			}
			if obtido := referencia.Reconhecidas(entradas); obtido != caso.esperado {
				t.Errorf("Reconhecidas = %v, esperava %v", obtido, caso.esperado)
			}
		})
	}
	t.Run("R1/nil", func(t *testing.T) {
		if referencia.Reconhecidas(nil) {
			t.Error("lista vazia não é reconhecida")
		}
	})
}

func TestDestaque(t *testing.T) {
	for _, caso := range []struct {
		nome, entrada string
		tipo          referencia.Tipo
		revisar       bool
		trecho        string
	}{
		{"D1/a livro", "SILVA, A. Solo urbano: teoria. 2. ed. São Paulo: Atlas, 2010. 120 p.", referencia.Livro, false, "Solo urbano"},
		{"D1/b tese", "SILVA, A. Solo urbano: teoria. 2019. 120 f. Tese (Doutorado em Geografia) – Universidade Alfa, São Paulo, 2019.", referencia.Tese, false, "Solo urbano"},
		{"D1/c capítulo", "SILVA, A. Solo urbano. In: SOUZA, B. (org.). Cidades e clima: ensaios. São Paulo: Atlas, 2018. p. 10-20.", referencia.Capitulo, false, "Cidades e clima"},
		{"D1/d artigo", "SILVA, A. Um estudo. Revista Alfa, v. 1, 2020.", referencia.Artigo, false, "Revista Alfa"},
		{"D1/e espaço antes dos dois-pontos", "SILVA, A. Solo urbano : teoria. São Paulo: Atlas, 2010.", referencia.Livro, false, "Solo urbano"},
		{"D2/a web", "SILVA, A. Solo urbano. Portal Alfa, 2021. Disponível em: https://exemplo.org/solo. Acesso em: 10 maio 2023.", referencia.Web, false, ""},
		{"D2/b livro a revisar", "SILVA, A. Solo urbano. São Paulo: Atlas, [s.d.].", referencia.Livro, true, ""},
		{"D2/c artigo com local", "SILVA, A. Um estudo. Revista Alfa, São Paulo, v. 1, n. 2, p. 3-4, 2020.", referencia.Artigo, true, ""},
		{"D2/d desconhecido", "Anotação solta do autor, sem formato de referência", referencia.Desconhecido, true, ""},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			r := referencia.Analisar(caso.entrada)
			if r.Tipo != caso.tipo || r.Revisar != caso.revisar {
				t.Fatalf("pré-condição: tipo %q e revisar %v", r.Tipo, r.Revisar)
			}
			inicio, fim := r.Destaque()
			esperadoInicio, esperadoFim := 0, 0
			if caso.trecho != "" {
				esperadoInicio = strings.Index(caso.entrada, caso.trecho)
				esperadoFim = esperadoInicio + len(caso.trecho)
			}
			if inicio != esperadoInicio || fim != esperadoFim {
				t.Errorf("destaque [%d:%d], esperava [%d:%d] %q", inicio, fim, esperadoInicio, esperadoFim, caso.trecho)
			}
		})
	}
	t.Run("D1/a posições em bytes", func(t *testing.T) {
		inicio, fim := referencia.Analisar("SILVA, A. Solo urbano: teoria. 2. ed. São Paulo: Atlas, 2010. 120 p.").Destaque()
		if inicio != 10 || fim != 21 {
			t.Errorf("destaque [%d:%d], esperava [10:21]", inicio, fim)
		}
	})
}
