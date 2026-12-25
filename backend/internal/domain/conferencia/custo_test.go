package conferencia_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/daniel-halos/formatador/internal/domain/conferencia"
)

// letras escreve i só com letras: código com dígito é descartado pelas regras.
func letras(i int) string {
	return string([]byte{byte('a' + i/17576%26), byte('a' + i/676%26), byte('a' + i/26%26), byte('a' + i%26)})
}

// particulas escreve i em binário com partículas de sobrenome.
func particulas(i int) string {
	var texto strings.Builder
	for ; i > 0; i /= 2 {
		texto.WriteString([]string{"de ", "da "}[i%2])
	}
	return texto.String()
}

// Entradas que cabem em um DOCX aceito e custavam tempo quadrático. O limite é
// folgado, inclusive com -race: separa linear de quadrático, não mede desempenho.
func TestConferirCustoDeEntradaHostil(t *testing.T) {
	if testing.Short() {
		t.Skip("mede tempo")
	}
	const limite = 15 * time.Second
	repetir := func(total int, item func(int) string) string {
		var texto strings.Builder
		for i := range total {
			texto.WriteString(item(i))
		}
		return texto.String()
	}

	for _, caso := range []struct {
		nome       string
		tipo       conferencia.Tipo
		paragrafos []string
		situacao   conferencia.Situacao
		itens      int
		comeca     string
		termina    string
	}{
		{"autores sem ano no mesmo parêntese", conferencia.TipoMaiusculas,
			[]string{"(" + strings.Repeat("a;", 300000) + "2020)"}, conferencia.Cumpre, 0, "", ""},
		{"autores sem ano antes de uma citação", conferencia.TipoMaiusculas,
			[]string{"(" + strings.Repeat("a;", 300000) + "b, 2020)"}, conferencia.NaoCumpre, 1, "a; a; ", "a; b, 2020"},
		{"citações distintas em minúsculas", conferencia.TipoMaiusculas,
			[]string{repetir(80000, func(i int) string { return "(" + letras(i) + ", 2020)" })},
			conferencia.NaoCumpre, 80000, "aaaa, 2020 · aaab, 2020", ", 2020"},
		{"tabelas distintas sem legenda", conferencia.TipoTabelasFiguras,
			[]string{repetir(80000, func(i int) string { return fmt.Sprintf("Tabela %06d ", i) })},
			conferencia.NaoCumpre, 80000, "Tabela 000000 é citada", "com esse número"},
		// Sobrenomes distintos no texto, iguais depois de tirar as partículas.
		{"sobrenomes que só diferem nas partículas", conferencia.TipoCitacoes,
			append([]string{repetir(4900, func(i int) string { return "(" + particulas(i) + "a, 2020)" }), "Referências"},
				slices.Repeat([]string{strings.Repeat("a", 400) + " 2020"}, 5000)...),
			conferencia.Verificar, 4900, "a, 2020 · da a, 2020", "a, 2020"},
		// Todo nome quase casa com toda autoria, e nenhum se repete.
		{"sobrenomes distintos que quase casam", conferencia.TipoCitacoes,
			append([]string{repetir(4900, func(i int) string {
				return "(" + strings.Repeat("á", 1+i/70) + "é" + strings.Repeat("á", 1+i%70) + ", 2020)"
			}), "Referências"},
				slices.Repeat([]string{strings.Repeat("á", 400) + " 2020"}, 5000)...),
			conferencia.Verificar, 4900, "áéá, 2020 · áéáá, 2020", "á, 2020"},
		{"poucos sobrenomes em todos os anos", conferencia.TipoCitacoes,
			append([]string{repetir(4800, func(i int) string {
				return fmt.Sprintf("(%s, %d)", strings.Repeat("a", 1+i/200), 1900+i%200)
			}), "Referências"},
				slices.Repeat([]string{strings.Repeat("a", 400) + repetir(200, func(i int) string { return fmt.Sprintf(" %d", 1900+i) })}, 5000)...),
			conferencia.Verificar, 4800, "a, 1900 · a, 1901", "a, 2099"},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			revista := conferencia.Revista{Regras: []conferencia.Regra{{Tipo: caso.tipo}}}
			inicio := time.Now()
			a := conferencia.Conferir(caso.paragrafos, revista)[0]
			gasto := time.Since(inicio)
			if gasto >= limite {
				t.Errorf("levou %v, o limite é %v", gasto, limite)
			}
			itens := 0
			if a.Detalhe != "" {
				itens = strings.Count(a.Detalhe, " · ") + 1
			}
			if a.Situacao != caso.situacao || itens != caso.itens {
				t.Errorf("%s com %d itens, esperava %s com %d", a.Situacao, itens, caso.situacao, caso.itens)
			}
			if !strings.HasPrefix(a.Detalhe, caso.comeca) || !strings.HasSuffix(a.Detalhe, caso.termina) {
				t.Errorf("detalhe começa com %.40q, esperava %q … %q", a.Detalhe, caso.comeca, caso.termina)
			}
		})
	}
}

func TestProblemaRepetidoApareceUmaVez(t *testing.T) {
	paragrafos := []string{
		"Ver Tabela 2, Figura 1, Tabelas 2 e Tabela 2 (Silva; Souza, 2020).",
		"Ver Figura 1 (Reis, 2019) e (Silva; Souza, 2020) e (Reis, 2019).",
		"Referências", "BARTH, O. M. Outro estudo. Scientia, v. 61, 2004.",
	}
	const semLegenda = " é citada, mas não há legenda com esse número"
	for _, caso := range []struct {
		tipo     conferencia.Tipo
		esperado string
	}{
		{conferencia.TipoTabelasFiguras, "Tabela 2" + semLegenda + " · Figura 1" + semLegenda},
		{conferencia.TipoMaiusculas, "Silva; Souza, 2020 · Reis, 2019"},
		{conferencia.TipoCitacoes, "Silva, 2020 · Reis, 2019"},
	} {
		a := conferencia.Conferir(paragrafos, conferencia.Revista{Regras: []conferencia.Regra{{Tipo: caso.tipo}}})[0]
		if a.Detalhe != caso.esperado {
			t.Errorf("%s: %q, esperava %q", caso.tipo, a.Detalhe, caso.esperado)
		}
	}
}
