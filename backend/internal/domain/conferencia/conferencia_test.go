package conferencia_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/daniel-halos/formatador/internal/domain/conferencia"
)

// artigo cumpre todas as exigências; cada caso estraga uma coisa só.
func artigo() []string {
	resumo := strings.Repeat("palavra ", 200)
	return []string{
		"Resumo: " + resumo,
		"Abstract: " + resumo,
		"Resumen: " + resumo,
		"A abelha poliniza (SILVA; SOUZA, 2020). Segundo Barth (2004), a amostra A298 (2023) varia.",
		"Tabela 1. Frequências",
		"Os dados estão na Tabela 1 e em (BARTH, 2004).",
		"Café (2024)",
		"Referências",
		"SILVA, A.; SOUZA, B. Um estudo. Revista, v. 1, 2020.",
		"BARTH, O. M. Outro estudo. Scientia, v. 61, 2004.",
	}
}

// mercator espelha revistas/mercator.yaml; o teste de infra/revistas garante
// que o arquivo real carrega.
func mercator() conferencia.Revista {
	return conferencia.Revista{Slug: "mercator", Nome: "Mercator", Fonte: "https://exemplo.org", Regras: []conferencia.Regra{
		{Tipo: conferencia.TipoTamanho, MaximoCaracteres: 40000},
		{Tipo: conferencia.TipoResumo, Palavras: 200, Tolerancia: 0.1, Linguas: []conferencia.Lingua{
			{Nome: "Resumo", Rotulos: []string{"resumo"}},
			{Nome: "Abstract", Rotulos: []string{"abstract"}},
			{Nome: "Resumen ou Résumé", Rotulos: []string{"resumen", "résumé"}},
		}},
		{Tipo: conferencia.TipoTabelasFiguras},
		{Tipo: conferencia.TipoCitacoes},
		{Tipo: conferencia.TipoMaiusculas},
	}}
}

func TestConferir(t *testing.T) {
	casos := []struct {
		nome     string
		muda     func([]string) []string
		regra    string
		situacao conferencia.Situacao
		contem   string
	}{
		{"artigo longo demais", func(p []string) []string {
			return append([]string{strings.Repeat("a", 40000)}, p...)
		}, "caracteres", conferencia.NaoCumpre, "40000"},
		{"resumo longo", func(p []string) []string {
			p[0] += strings.Repeat("palavra ", 40)
			return p
		}, "resumo", conferencia.Verificar, "240"},
		{"falta um resumo", func(p []string) []string { return p[1:] }, "resumo", conferencia.NaoCumpre, "Resumo"},
		{"tabela citada sem legenda", func(p []string) []string {
			p[3] += " Ver Tabela 7, abaixo."
			return p
		}, "tabelas_figuras", conferencia.NaoCumpre, "Tabela 7"},
		{"citação sem referência", func(p []string) []string {
			p[3] += " (FONSECA et al., 2013)"
			return p
		}, "citacoes_sem_referencia", conferencia.Verificar, "FONSECA, 2013"},
		{"referência não citada", func(p []string) []string {
			return append(p, "DÓREA, M. C. Perfil botânico. Acta, v. 24, 2010.")
		}, "referencias_nao_citadas", conferencia.NaoCumpre, "DÓREA"},
		{"citação em minúsculas", func(p []string) []string {
			p[3] += " (Silva; Souza, 2020)"
			return p
		}, "maiusculas", conferencia.NaoCumpre, "Silva; Souza, 2020"},
	}
	exigencias := mercator()

	for _, achado := range conferencia.Conferir(artigo(), exigencias) {
		if achado.Situacao != conferencia.Cumpre {
			t.Errorf("artigo correto: %s = %s (%s)", achado.Regra, achado.Situacao, achado.Detalhe)
		}
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			for _, achado := range conferencia.Conferir(caso.muda(artigo()), exigencias) {
				if achado.Regra != caso.regra {
					continue
				}
				if achado.Situacao != caso.situacao || !strings.Contains(achado.Detalhe, caso.contem) {
					t.Fatalf("obtido %s %q, esperava %s com %q", achado.Situacao, achado.Detalhe, caso.situacao, caso.contem)
				}
				return
			}
			t.Fatalf("regra %s ausente", caso.regra)
		})
	}
}

func TestConferirSemListaDeReferencias(t *testing.T) {
	exigencias := mercator()
	for _, achado := range conferencia.Conferir([]string{"Texto (SILVA, 2020)."}, exigencias) {
		if strings.HasPrefix(achado.Regra, "citacoes") && achado.Situacao == conferencia.Cumpre {
			t.Fatal("sem lista de referências nada pode ser dado como cumprido")
		}
	}
}

func TestRevistaSemRegraNaoReprova(t *testing.T) {
	revista := conferencia.Revista{Regras: []conferencia.Regra{{Tipo: conferencia.TipoTamanho, MaximoCaracteres: 5}}}
	achados := conferencia.Conferir([]string{"curto"}, revista)
	if len(achados) != 1 || achados[0].Situacao != conferencia.Cumpre {
		t.Fatalf("só a regra declarada deve rodar e cumprir: %+v", achados)
	}
}

func TestNovoCatalogoRecusa(t *testing.T) {
	boa := conferencia.Revista{Slug: "a", Nome: "A", Fonte: "f", Regras: []conferencia.Regra{{Tipo: conferencia.TipoCitacoes}}}
	if _, err := conferencia.NovoCatalogo([]conferencia.Revista{boa, boa}); err == nil {
		t.Fatal("slug repetido deve falhar")
	}
	repetida := boa
	repetida.Regras = []conferencia.Regra{{Tipo: conferencia.TipoCitacoes}, {Tipo: conferencia.TipoCitacoes}}
	if _, err := conferencia.NovoCatalogo([]conferencia.Revista{repetida}); err == nil {
		t.Fatal("tipo de regra repetido deve falhar")
	}
}

func TestValidarRecusa(t *testing.T) {
	resumo := func() conferencia.Regra {
		return conferencia.Regra{Tipo: conferencia.TipoResumo, Palavras: 200, Linguas: []conferencia.Lingua{{Nome: "R", Rotulos: []string{"resumo"}}}}
	}
	com := func(muda func(*conferencia.Revista)) conferencia.Revista {
		r := conferencia.Revista{Slug: "a", Nome: "A", Fonte: "f", Regras: []conferencia.Regra{resumo()}}
		muda(&r)
		return r
	}
	casos := map[string]conferencia.Revista{
		"slug inválido":     com(func(r *conferencia.Revista) { r.Slug = "Ruim Slug" }),
		"nome vazio":        com(func(r *conferencia.Revista) { r.Nome = "" }),
		"fonte vazia":       com(func(r *conferencia.Revista) { r.Fonte = " " }),
		"sem regras":        com(func(r *conferencia.Revista) { r.Regras = nil }),
		"tipo desconhecido": com(func(r *conferencia.Revista) { r.Regras = []conferencia.Regra{{Tipo: "x"}} }),
		"tamanho zerado":    com(func(r *conferencia.Revista) { r.Regras = []conferencia.Regra{{Tipo: conferencia.TipoTamanho}} }),
		"palavras zeradas":  com(func(r *conferencia.Revista) { r.Regras[0].Palavras = 0 }),
		"tolerância >= 1":   com(func(r *conferencia.Revista) { r.Regras[0].Tolerancia = 1 }),
		"tolerância < 0":    com(func(r *conferencia.Revista) { r.Regras[0].Tolerancia = -0.1 }),
		"língua sem rótulo": com(func(r *conferencia.Revista) { r.Regras[0].Linguas = []conferencia.Lingua{{Nome: "R"}} }),
		"rótulo maiúsculo":  com(func(r *conferencia.Revista) { r.Regras[0].Linguas[0].Rotulos = []string{"Resumo"} }),
		"rótulo vazio":      com(func(r *conferencia.Revista) { r.Regras[0].Linguas[0].Rotulos = []string{""} }),
		"sem línguas":       com(func(r *conferencia.Revista) { r.Regras[0].Linguas = nil }),
	}
	if err := com(func(*conferencia.Revista) {}).Validar(); err != nil {
		t.Fatalf("revista válida recusada: %v", err)
	}
	for nome, revista := range casos {
		if revista.Validar() == nil {
			t.Errorf("%s: deveria ser recusada", nome)
		}
	}
}

func TestSobrenomeComoPalavraInteira(t *testing.T) {
	paragrafos := []string{"Segundo (REIS, 2020) o dado.", "Referências", "FREITAS, A. Um estudo qualquer sobre o tema. Revista, 2020."}
	revista := conferencia.Revista{Regras: []conferencia.Regra{{Tipo: conferencia.TipoCitacoes}}}
	for _, achado := range conferencia.Conferir(paragrafos, revista) {
		if achado.Regra == "citacoes_sem_referencia" && !strings.Contains(achado.Detalhe, "REIS, 2020") {
			t.Fatalf("REIS não pode casar com FREITAS: %+v", achado)
		}
	}
}

func TestCitacoesDuplicadasEResumoComRotuloSozinho(t *testing.T) {
	revista := conferencia.Revista{Regras: []conferencia.Regra{
		{Tipo: conferencia.TipoResumo, Palavras: 10, Tolerancia: 0.1, Linguas: []conferencia.Lingua{{Nome: "Resumo", Rotulos: []string{"resumo"}}}},
		{Tipo: conferencia.TipoMaiusculas},
	}}
	achados := conferencia.Conferir([]string{"Resumo", strings.Repeat("a ", 10), "Ver (Silva, 2020) e (Silva, 2020)."}, revista)
	if achados[0].Situacao != conferencia.Cumpre {
		t.Fatalf("resumo na linha seguinte ao rótulo: %+v", achados[0])
	}
	if strings.Count(achados[1].Detalhe, "Silva, 2020") != 1 {
		t.Fatalf("duplicata deve aparecer uma vez: %+v", achados[1])
	}
	for palavras, esperado := range map[int]conferencia.Situacao{9: conferencia.Cumpre, 11: conferencia.Cumpre, 8: conferencia.Verificar, 12: conferencia.Verificar} {
		a := conferencia.Conferir([]string{"Resumo: " + strings.Repeat("a ", palavras)}, conferencia.Revista{Regras: revista.Regras[:1]})
		if a[0].Situacao != esperado {
			t.Errorf("%d palavras: %s, esperava %s", palavras, a[0].Situacao, esperado)
		}
	}
}

func TestLimiteDeItensConferidos(t *testing.T) {
	paragrafos := []string{}
	for i := range 5001 {
		paragrafos = append(paragrafos, fmt.Sprintf("Texto (AUTOR%c%c%c, 20%02d).", 'A'+i%26, 'A'+i/26%26, 'A'+i/676%26, i%100))
	}
	paragrafos = append(paragrafos, "Referências", strings.Repeat("x", 40))
	revista := conferencia.Revista{Regras: []conferencia.Regra{{Tipo: conferencia.TipoCitacoes}}}
	for _, a := range conferencia.Conferir(paragrafos, revista) {
		if a.Situacao != conferencia.Verificar {
			t.Fatalf("acima do teto nada é dado como cumprido: %+v", a)
		}
	}
}

// conferirSoCitacoes devolve os achados das duas regras de citação.
func conferirSoCitacoes(t *testing.T, paragrafos []string) (sem, nao conferencia.Achado) {
	t.Helper()
	achados := conferencia.Conferir(paragrafos, conferencia.Revista{Regras: []conferencia.Regra{{Tipo: conferencia.TipoCitacoes}}})
	if len(achados) != 2 || achados[0].Regra != "citacoes_sem_referencia" || achados[1].Regra != "referencias_nao_citadas" {
		t.Fatalf("esperava as duas regras de citação, obtive %d achados", len(achados))
	}
	return achados[0], achados[1]
}

func TestCruzamentoPelaEstrutura(t *testing.T) {
	for _, caso := range []struct{ nome, frase, referencia, semReferencia, naoCitada string }{
		{"F4-5i REIS não casa com FREITAS", "Segundo (REIS, 2020) o dado.",
			"FREITAS, A. Um estudo qualquer sobre o tema. Revista, v. 1, 2020.", "REIS, 2020", "FREITAS, A."},
		{"F4-5i ano do título não é o da obra", "Segundo (SILVA, 1964) o dado.",
			"SILVA, A. O Brasil em 1964. Revista, v. 1, 2020.", "SILVA, 1964", "SILVA, A. O Brasil"},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			sem, nao := conferirSoCitacoes(t, []string{caso.frase, "Referências", caso.referencia})
			if sem.Situacao != conferencia.Verificar || sem.Detalhe != caso.semReferencia {
				t.Errorf("sem referência: %s %q, esperava verificar %q", sem.Situacao, sem.Detalhe, caso.semReferencia)
			}
			if nao.Situacao != conferencia.NaoCumpre || !strings.Contains(nao.Detalhe, caso.naoCitada) {
				t.Errorf("não citada: %s %q, esperava nao_cumpre com %q", nao.Situacao, nao.Detalhe, caso.naoCitada)
			}
		})
	}
}

func TestLimiteDeReferencias(t *testing.T) {
	for _, caso := range []struct {
		nome     string
		total    int
		situacao conferencia.Situacao
		contem   string
	}{
		{"F4-6d no teto", 5000, conferencia.Cumpre, ""},
		{"F4-6d acima do teto", 5001, conferencia.Verificar, "itens demais"},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			paragrafos := []string{"Segundo (SILVA, 2020) o dado.", "Referências"}
			for range caso.total {
				paragrafos = append(paragrafos, "SILVA, A. Um estudo. Revista, v. 1, 2020.")
			}
			sem, nao := conferirSoCitacoes(t, paragrafos)
			for _, a := range []conferencia.Achado{sem, nao} {
				if a.Situacao != caso.situacao || !strings.Contains(a.Detalhe, caso.contem) {
					t.Errorf("%s: %s %.80q, esperava %s com %q", a.Regra, a.Situacao, a.Detalhe, caso.situacao, caso.contem)
				}
			}
		})
	}
}
