package webservices_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/domain/ruleset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type catalogoVazio struct{}

func (catalogoVazio) ListarDisponiveis(context.Context) ([]ruleset.Resumo, error) { return nil, nil }

func TestCatalogoVazioSaiComoListaENaoNull(t *testing.T) {
	servico, err := webservices.NovoServicoCatalogo(catalogoVazio{})
	require.NoError(t, err)

	perfis, err := servico.Listar(context.Background())
	require.NoError(t, err)
	corpo, err := json.Marshal(perfis)
	require.NoError(t, err)

	assert.Equal(t, "[]", string(corpo))
}
