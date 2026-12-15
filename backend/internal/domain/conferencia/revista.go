package conferencia

import (
	"regexp"
	"slices"
	"strings"

	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// Tipo identifica uma regra que o motor sabe verificar. Revista nova só
// combina tipos que já existem; tipo novo é código, uma vez, para todas.
type Tipo string

// Tipos de regra conhecidos.
const (
	TipoTamanho        Tipo = "tamanho"
	TipoResumo         Tipo = "resumo"
	TipoTabelasFiguras Tipo = "tabelas_figuras"
	TipoCitacoes       Tipo = "citacoes"
	TipoMaiusculas     Tipo = "maiusculas_na_citacao"
)

// toleranciaPadrao é escolha nossa para o "aproximadamente" das diretrizes.
const toleranciaPadrao = 0.1

// Lingua é um resumo exigido: o nome que aparece no relatório e os rótulos
// (em minúsculas) com que o parágrafo começa.
type Lingua struct {
	Nome    string   `yaml:"nome"`
	Rotulos []string `yaml:"rotulos"`
}

// Regra é uma exigência da revista. Só os campos do seu Tipo contam.
type Regra struct {
	Tipo             Tipo `yaml:"tipo"`
	MaximoCaracteres int  `yaml:"maximo_caracteres"`
	Palavras         int  `yaml:"palavras"`
	// Tolerancia 0 usa o padrão (10%); contagem exata não é suportada.
	Tolerancia float64  `yaml:"tolerancia"`
	Linguas    []Lingua `yaml:"linguas"`
}

// Revista é o que uma revista publica nas diretrizes, em forma de dados.
type Revista struct {
	Slug   string  `yaml:"slug" json:"slug"`
	Nome   string  `yaml:"nome" json:"nome"`
	Fonte  string  `yaml:"fonte" json:"fonte"`
	Regras []Regra `yaml:"regras" json:"-"`
}

var slugValido = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Validar recusa revista incompleta: melhor falhar ao subir do que conferir
// com um limite zerado.
func (r Revista) Validar() error {
	invalidos := errors.NovoErroValidacaoCampos("revista inválida")
	if !slugValido.MatchString(r.Slug) {
		invalidos.Acrescentar("slug", "use minúsculas, números e hífen")
	}
	if strings.TrimSpace(r.Nome) == "" || strings.TrimSpace(r.Fonte) == "" {
		invalidos.Acrescentar("nome", "nome e fonte são obrigatórios")
	}
	if len(r.Regras) == 0 {
		invalidos.Acrescentar("regras", "informe ao menos uma regra")
	}
	vistos := map[Tipo]bool{}
	for _, regra := range r.Regras {
		if vistos[regra.Tipo] {
			invalidos.Acrescentar("regras", "tipo repetido: "+string(regra.Tipo))
		}
		vistos[regra.Tipo] = true
		if mensagem := regra.problema(); mensagem != "" {
			invalidos.Acrescentar("regras", string(regra.Tipo)+": "+mensagem)
		}
	}
	if invalidos.TemCampos() {
		return invalidos
	}
	return nil
}

func (r Regra) problema() string {
	switch r.Tipo {
	case TipoTamanho:
		if r.MaximoCaracteres <= 0 {
			return "maximo_caracteres deve ser positivo"
		}
	case TipoResumo:
		if r.Palavras <= 0 || r.Tolerancia < 0 || r.Tolerancia >= 1 || len(r.Linguas) == 0 {
			return "informe palavras positivas, tolerancia entre 0 e 1 e ao menos uma lingua"
		}
		for _, lingua := range r.Linguas {
			if lingua.Nome == "" || len(lingua.Rotulos) == 0 {
				return "toda lingua precisa de nome e rotulos"
			}
			for _, rotulo := range lingua.Rotulos {
				// O texto do documento é comparado em minúsculas.
				if rotulo == "" || rotulo != strings.ToLower(rotulo) {
					return "rotulos devem ser não vazios e em minusculas"
				}
			}
		}
	case TipoTabelasFiguras, TipoCitacoes, TipoMaiusculas:
	default:
		return "tipo desconhecido"
	}
	return ""
}

// Catalogo é o conjunto de revistas conferíveis, montado na subida.
type Catalogo struct {
	revistas []Revista
}

// NovoCatalogo valida as revistas e recusa slug repetido.
func NovoCatalogo(revistas []Revista) (*Catalogo, error) {
	ordenadas := slices.Clone(revistas)
	slices.SortFunc(ordenadas, func(a, b Revista) int { return strings.Compare(a.Slug, b.Slug) })
	for i, revista := range ordenadas {
		if err := revista.Validar(); err != nil {
			return nil, errors.Envolver(err, "revista "+revista.Slug)
		}
		if i > 0 && ordenadas[i-1].Slug == revista.Slug {
			return nil, errors.NovoErroValidacao("slug", "slug repetido: "+revista.Slug)
		}
	}
	return &Catalogo{revistas: ordenadas}, nil
}

// Listar devolve as revistas em ordem de slug.
func (c *Catalogo) Listar() []Revista { return slices.Clone(c.revistas) }

// Obter busca uma revista pelo slug.
func (c *Catalogo) Obter(slug string) (Revista, bool) {
	for _, revista := range c.revistas {
		if revista.Slug == slug {
			return revista, true
		}
	}
	return Revista{}, false
}
