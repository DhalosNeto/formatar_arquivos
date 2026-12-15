package revistas_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/daniel-halos/formatador/internal/infra/revistas"
	embutidas "github.com/daniel-halos/formatador/revistas"
)

const valida = `slug: teste
nome: Revista de Teste
fonte: https://exemplo.org
regras:
  - tipo: tamanho
    maximo_caracteres: 100
`

func TestCarregarEmbutidas(t *testing.T) {
	catalogo, err := revistas.Carregar(embutidas.Arquivos)
	if err != nil {
		t.Fatalf("revistas embutidas devem ser válidas: %v", err)
	}
	if _, ok := catalogo.Obter("mercator"); !ok {
		t.Fatal("mercator ausente")
	}
}

func TestCarregarRecusa(t *testing.T) {
	casos := []struct{ nome, conteudo string }{
		{"vazio", ""},
		{"campo desconhecido", valida + "extra: 1\n"},
		{"tipo de regra desconhecido", strings.Replace(valida, "tamanho", "inventado", 1)},
		{"limite zerado", strings.Replace(valida, "100", "0", 1)},
		{"slug invalido", strings.Replace(valida, "slug: teste", "slug: Teste Ruim", 1)},
		{"sem regras", "slug: teste\nnome: a\nfonte: b\nregras: []\n"},
		{"grande demais", valida + "# " + strings.Repeat("x", revistas.TamanhoMaximoBytes)},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			sistema := fstest.MapFS{"teste.yaml": {Data: []byte(caso.conteudo)}}
			if _, err := revistas.Carregar(sistema); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}

func TestCarregarSlugRepetido(t *testing.T) {
	sistema := fstest.MapFS{"a.yaml": {Data: []byte(valida)}, "b.yaml": {Data: []byte(valida)}}
	if _, err := revistas.Carregar(sistema); err == nil {
		t.Fatal("slug repetido deve falhar")
	}
}

func TestErroNaoEcoaConteudo(t *testing.T) {
	sistema := fstest.MapFS{"x.yaml": {Data: []byte("segredo-do-autor: [")}}
	_, err := revistas.Carregar(sistema)
	if err == nil || strings.Contains(err.Error(), "segredo") {
		t.Fatalf("erro deve existir e não ecoar conteúdo: %v", err)
	}
}
