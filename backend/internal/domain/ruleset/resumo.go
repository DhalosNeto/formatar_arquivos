package ruleset

import "github.com/google/uuid"

// Resumo identifica um perfil no catálogo, sem as medidas.
type Resumo struct {
	ID     uuid.UUID
	Slug   string
	Versao int
	Nome   string
	Fonte  string
}
