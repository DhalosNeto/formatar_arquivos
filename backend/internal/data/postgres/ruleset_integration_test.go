//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/daniel-halos/formatador/internal/domain/ruleset"
	"github.com/daniel-halos/formatador/internal/infra/errors"
	infraruleset "github.com/daniel-halos/formatador/internal/infra/ruleset"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// apontar devolve o endereço de um literal. Nos cinco campos opcionais de
// Corpo, ponteiro é "a norma diz isto" e nil é "a norma é silente" (C1).
func apontar[T any](valor T) *T { return &valor }

func perfilSeed() ruleset.Definicao {
	return ruleset.Definicao{Slug: "teste-" + uuid.NewString(), Versao: 1, Nome: "Perfil sintético 文 😀 ação", Fonte: "https://example.org/perfil", Pagina: ruleset.Pagina{LarguraCM: 20, AlturaCM: 28}, Corpo: ruleset.Corpo{Fonte: apontar("Fonte Sintética"), TamanhoPT: 11, Entrelinha: 1.25, Alinhamento: apontar("justificado")}}
}

type estadoSeed struct {
	ID, Nome, JSON, Checksum, Tupla string
	Ativo                           bool
}

func lerSeed(t *testing.T, perfil ruleset.Definicao) estadoSeed {
	t.Helper()
	var estado estadoSeed
	require.NoError(t, bancoSQL.QueryRowContext(context.Background(),
		"SELECT id, nome, definicao::text, checksum, ativo, xmin::text || ctid::text FROM rulesets WHERE slug=$1 AND versao=$2",
		perfil.Slug, perfil.Versao).Scan(&estado.ID, &estado.Nome, &estado.JSON, &estado.Checksum, &estado.Ativo, &estado.Tupla))
	return estado
}

func contarSeed(t *testing.T, slug string) int {
	t.Helper()
	var quantidade int
	require.NoError(t, bancoSQL.QueryRowContext(context.Background(), "SELECT count(*) FROM rulesets WHERE slug=$1", slug).Scan(&quantidade))
	return quantidade
}

func TestSemearInsercaoRepeticaoENovaVersao(t *testing.T) {
	ctx := context.Background()
	perfil := perfilSeed()
	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}))
	original := lerSeed(t, perfil)
	serializado, err := json.Marshal(perfil)
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("%x", sha256.Sum256(serializado)), original.Checksum)
	assert.JSONEq(t, string(serializado), original.JSON)
	assert.Equal(t, perfil.Nome, original.Nome)
	assert.True(t, original.Ativo)
	_, err = uuid.Parse(original.ID)
	assert.NoError(t, err)
	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil, perfil}))
	assert.Equal(t, original, lerSeed(t, perfil), "repetir não pode executar UPDATE, nem mesmo com valores iguais")

	// Alteração administrativa da fixture: o seed não pode reativar nem recalcular hash.
	_, err = bancoSQL.ExecContext(ctx, "UPDATE rulesets SET ativo=false, checksum=$2 WHERE slug=$1", perfil.Slug, "checksum-legado")
	require.NoError(t, err)
	inativo := lerSeed(t, perfil)
	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}))
	assert.Equal(t, inativo, lerSeed(t, perfil))
	nova := perfil
	nova.Versao = 2
	nova.Corpo.TamanhoPT = 15
	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{nova}))
	assert.Equal(t, 2, contarSeed(t, perfil.Slug))
	assert.NotEqual(t, original.ID, lerSeed(t, nova).ID)
	assert.Equal(t, inativo, lerSeed(t, perfil))
}

func TestSemearConflitoDesfazInsercaoAnterior(t *testing.T) {
	casos := []struct {
		nome    string
		alterar func(*ruleset.Definicao)
	}{
		{"definicao_diferente", func(d *ruleset.Definicao) { d.Corpo.TamanhoPT = 15 }},
		{"somente_nome_diferente", func(d *ruleset.Definicao) { d.Nome = "Outro perfil" }},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			ctx := context.Background()
			existente := perfilSeed()
			existente.Slug = "z-existente-" + uuid.NewString()
			novo := perfilSeed()
			novo.Slug = "a-novo-" + uuid.NewString()
			require.Less(t, novo.Slug, existente.Slug)
			require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{existente}))
			original := lerSeed(t, existente)
			alterado := existente
			caso.alterar(&alterado)
			var conflito *errors.ErroConflito
			assert.ErrorAs(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{alterado, novo}), &conflito)
			assert.Zero(t, contarSeed(t, novo.Slug))
			assert.Equal(t, original, lerSeed(t, existente))
		})
	}
}

func TestSemearComparaNomeDaColuna(t *testing.T) {
	perfil := perfilSeed()
	ctx := context.Background()
	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}))
	_, err := bancoSQL.ExecContext(ctx, "UPDATE rulesets SET nome=$2 WHERE slug=$1", perfil.Slug, "Nome divergente apenas na coluna")
	require.NoError(t, err)
	original := lerSeed(t, perfil)
	var conflito *errors.ErroConflito
	assert.ErrorAs(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}), &conflito)
	assert.Equal(t, original, lerSeed(t, perfil))
}

func TestSemearDuplicatasDivergentes(t *testing.T) {
	perfil := perfilSeed()
	alterado := perfil
	alterado.Corpo.TamanhoPT = 15
	var conflito *errors.ErroConflito
	assert.ErrorAs(t, gerente.Rulesets().Semear(context.Background(), []ruleset.Definicao{perfil, alterado}), &conflito)
	assert.Zero(t, contarSeed(t, perfil.Slug))
}

func TestSemearLoteInvalidoECancelado(t *testing.T) {
	t.Run("valido_seguido_de_invalido", func(t *testing.T) {
		perfil := perfilSeed()
		var validacao *errors.ErroValidacao
		assert.ErrorAs(t, gerente.Rulesets().Semear(context.Background(), []ruleset.Definicao{perfil, {}}), &validacao)
		assert.Zero(t, contarSeed(t, perfil.Slug))
	})
	t.Run("contexto_cancelado", func(t *testing.T) {
		perfil := perfilSeed()
		ctx, cancelar := context.WithCancel(context.Background())
		cancelar()
		assert.Error(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}))
		assert.Zero(t, contarSeed(t, perfil.Slug))
	})
	for _, caso := range []struct {
		nome string
		lote []ruleset.Definicao
	}{
		{"lote_nil", nil}, {"lote_vazio", []ruleset.Definicao{}},
	} {
		t.Run(caso.nome, func(t *testing.T) { assert.NoError(t, gerente.Rulesets().Semear(context.Background(), caso.lote)) })
	}
}

func TestSemearLimite4096(t *testing.T) {
	perfil := perfilSeed()
	lote := make([]ruleset.Definicao, 4096)
	for i := range lote {
		lote[i] = perfil
		lote[i].Versao = i + 1
	}
	require.NoError(t, gerente.Rulesets().Semear(context.Background(), lote))
	assert.Equal(t, 4096, contarSeed(t, perfil.Slug))
}

func TestSemearConcorrenteOrdemInversa(t *testing.T) {
	// Canais sincronizam a largada; o prazo é apenas proteção contra deadlock.
	ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()
	primeiro, segundo := perfilSeed(), perfilSeed()
	primeiro.Slug = "a-" + uuid.NewString()
	segundo.Slug = "z-" + uuid.NewString()
	versao2 := primeiro
	versao2.Versao = 2
	inicio := make(chan struct{})
	resultados := make(chan error, 8)
	for i := range 8 {
		lote := []ruleset.Definicao{primeiro, versao2, segundo}
		if i%2 != 0 {
			lote = []ruleset.Definicao{segundo, versao2, primeiro}
		}
		go func() {
			<-inicio
			resultados <- gerente.Rulesets().Semear(ctx, lote)
		}()
	}
	close(inicio)
	for range 8 {
		assert.NoError(t, <-resultados)
	}
	assert.Equal(t, 2, contarSeed(t, primeiro.Slug))
	assert.Equal(t, 1, contarSeed(t, segundo.Slug))
}

func TestSemearConcorrenteDivergente(t *testing.T) {
	ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()
	primeiro := perfilSeed()
	segundo := primeiro
	segundo.Corpo.TamanhoPT = 15
	inicio := make(chan struct{})
	type resultado struct {
		perfil ruleset.Definicao
		err    error
	}
	resultados := make(chan resultado, 2)
	for _, perfil := range []ruleset.Definicao{primeiro, segundo} {
		go func() {
			<-inicio
			resultados <- resultado{perfil, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil})}
		}()
	}
	close(inicio)
	sucessos, conflitos := 0, 0
	for range 2 {
		resultado := <-resultados
		if resultado.err == nil {
			sucessos++
			serializado, err := json.Marshal(resultado.perfil)
			require.NoError(t, err)
			gravado := lerSeed(t, resultado.perfil)
			assert.JSONEq(t, string(serializado), gravado.JSON)
			assert.Equal(t, fmt.Sprintf("%x", sha256.Sum256(serializado)), gravado.Checksum)
		} else {
			var conflito *errors.ErroConflito
			if assert.ErrorAs(t, resultado.err, &conflito) {
				conflitos++
			}
		}
	}
	assert.Equal(t, 1, sucessos)
	assert.Equal(t, 1, conflitos)
	assert.Equal(t, 1, contarSeed(t, primeiro.Slug))
}

func TestSemearPrazoDuranteLock(t *testing.T) {
	perfil := perfilSeed()
	require.NoError(t, gerente.Rulesets().Semear(context.Background(), []ruleset.Definicao{perfil}))
	transacao, err := bancoSQL.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() {
		if transacao != nil {
			assert.NoError(t, transacao.Rollback())
		}
	}()
	var id string
	require.NoError(t, transacao.QueryRowContext(context.Background(),
		"SELECT id FROM rulesets WHERE slug=$1 AND versao=$2 FOR UPDATE", perfil.Slug, perfil.Versao).Scan(&id))
	ctx, cancelar := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelar()
	assert.ErrorIs(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}), context.DeadlineExceeded)
	require.NoError(t, transacao.Rollback())
	transacao = nil
	assert.Equal(t, id, lerSeed(t, perfil).ID)
}

// ---------------------------------------------------------------------------
// Recorte f3-leitura-ruleset-por-id — C3 ((*RepositorioRuleset).ObterPorID),
// critérios A8-A14. Exigem Postgres real (testcontainers).
// ---------------------------------------------------------------------------

func semearEObterID(t *testing.T, perfil ruleset.Definicao) uuid.UUID {
	t.Helper()
	require.NoError(t, perfil.Validar(), "pré-condição: o perfil semeado tem de ser válido")
	require.NoError(t, gerente.Rulesets().Semear(context.Background(), []ruleset.Definicao{perfil}))
	id, err := uuid.Parse(lerSeed(t, perfil).ID)
	require.NoError(t, err)
	return id
}

// inserirRulesetDireto grava por SQL direto, sem passar pela porta de seed: é o
// caminho que ruleset.go:66-67 reconhece como fora da garantia de imutabilidade
// e o único jeito de produzir linha corrompida.
func inserirRulesetDireto(t *testing.T, slug string, versao int, nome string, definicao []byte) uuid.UUID {
	t.Helper()
	var id string
	require.NoError(t, bancoSQL.QueryRowContext(context.Background(),
		"INSERT INTO rulesets (slug,versao,nome,definicao,checksum) VALUES ($1,$2,$3,$4::jsonb,$5) RETURNING id",
		slug, versao, nome, string(definicao), fmt.Sprintf("%x", sha256.Sum256(definicao))).Scan(&id))
	convertido, err := uuid.Parse(id)
	require.NoError(t, err)
	return convertido
}

func alterarUmaLinha(t *testing.T, comando string, argumentos ...any) {
	t.Helper()
	resultado, err := bancoSQL.ExecContext(context.Background(), comando, argumentos...)
	require.NoError(t, err)
	afetadas, err := resultado.RowsAffected()
	require.NoError(t, err)
	require.Equal(t, int64(1), afetadas, "pré-condição: a fixture tinha de alterar exatamente uma linha")
}

func definicaoGravada(t *testing.T, id uuid.UUID) ruleset.Definicao {
	t.Helper()
	var bruto string
	require.NoError(t, bancoSQL.QueryRowContext(context.Background(),
		"SELECT definicao::text FROM rulesets WHERE id=$1::uuid", id.String()).Scan(&bruto))
	var definicao ruleset.Definicao
	require.NoError(t, json.Unmarshal([]byte(bruto), &definicao))
	return definicao
}

func octetosGravados(t *testing.T, id uuid.UUID) int {
	t.Helper()
	var octetos int
	require.NoError(t, bancoSQL.QueryRowContext(context.Background(),
		"SELECT octet_length(definicao::text) FROM rulesets WHERE id=$1::uuid", id.String()).Scan(&octetos))
	return octetos
}

// perfilSeedCompleto preenche margens e espaçamentos, que perfilSeed deixa em
// zero: sem isso o Equal de A8 passaria mesmo perdendo campos aninhados.
func perfilSeedCompleto() ruleset.Definicao {
	perfil := perfilSeed()
	perfil.Pagina.Margens = ruleset.Margens{SuperiorCM: 3, InferiorCM: 2, EsquerdaCM: 3, DireitaCM: 2}
	perfil.Corpo.RecuoCM = apontar(1.25)
	perfil.Corpo.EspacoAntesPT = apontar(6.0)
	perfil.Corpo.EspacoDepoisPT = apontar(12.0)
	return perfil
}

// A8
func TestObterRulesetPorIDDevolvePerfilSemeado(t *testing.T) {
	perfil := perfilSeedCompleto()
	id := semearEObterID(t, perfil)

	obtida, ativo, err := gerente.RulesetsConsulta().ObterPorID(context.Background(), id)

	require.NoError(t, err)
	assert.Equal(t, perfil, obtida)
	assert.Equal(t, perfil.Pagina.Margens, obtida.Pagina.Margens)
	assert.Equal(t, perfil.Corpo, obtida.Corpo)
	assert.True(t, ativo, "linha recém-semeada tem ativo=true por DEFAULT")
}

// A9
func TestObterRulesetPorIDInexistente(t *testing.T) {
	for _, caso := range []struct {
		nome string
		id   uuid.UUID
	}{
		{"uuid_aleatorio", uuid.New()},
		{"uuid_nil", uuid.Nil},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			definicao, ativo, err := gerente.RulesetsConsulta().ObterPorID(context.Background(), caso.id)

			require.Error(t, err)
			var naoEncontrado *errors.ErroNaoEncontrado
			require.True(t, errors.Como(err, &naoEncontrado), "esperado *ErroNaoEncontrado, obtido %T", err)
			assert.Equal(t, "ruleset", naoEncontrado.Recurso)
			var validacao *errors.ErroValidacao
			assert.False(t, errors.Como(err, &validacao), "id inexistente não é erro de quem fez a requisição")
			assert.False(t, errors.E(err, pgx.ErrNoRows), "erro cru do driver não pode atravessar a porta")
			assert.Zero(t, definicao)
			assert.False(t, ativo)
		})
	}
}

// A10: falha de DOIS jeitos — se alguém acrescentar `AND ativo` ao WHERE, ou se
// o flag não for propagado.
func TestObterRulesetPorIDDevolveFlagInativoSemFiltrar(t *testing.T) {
	perfil := perfilSeedCompleto()
	id := semearEObterID(t, perfil)
	alterarUmaLinha(t, "UPDATE rulesets SET ativo=false WHERE id=$1::uuid", id.String())

	obtida, ativo, err := gerente.RulesetsConsulta().ObterPorID(context.Background(), id)

	require.NoError(t, err, "`AND ativo` no WHERE quebraria a reprodutibilidade de um job já existente")
	assert.Equal(t, perfil, obtida)
	assert.False(t, ativo, "sem o flag propagado o gate futuro na criação de job custaria segunda query")
}

// A11: prova que a revalidação de C2 está no caminho real da leitura, não só na
// função pura. Colunas slug/versao batem com o JSON, então só Validar pode falhar.
func TestObterRulesetPorIDRecusaDefinicaoInvalidaNoBanco(t *testing.T) {
	perfil := perfilSeedCompleto()
	perfil.Slug = "Slug_Invalido-" + uuid.NewString()
	require.Error(t, perfil.Validar(), "pré-condição: slug fora do kebab-case tem de reprovar")
	dados, err := json.Marshal(perfil)
	require.NoError(t, err)
	id := inserirRulesetDireto(t, perfil.Slug, perfil.Versao, perfil.Nome, dados)

	definicao, _, err := gerente.RulesetsConsulta().ObterPorID(context.Background(), id)

	require.Error(t, err)
	var aplicacao *errors.ErroAplicacao
	require.True(t, errors.Como(err, &aplicacao), "corrupção de servidor é 500, obtido %T", err)
	var validacao *errors.ErroValidacao
	assert.False(t, errors.Como(err, &validacao), "dado gravado pelo próprio servidor não é culpa do cliente")
	assert.Zero(t, definicao)
}

// A12: procedência. A UNIQUE (slug,versao) vive nas COLUNAS; se o JSON divergir,
// o documento registraria procedência que não corresponde à linha lida e o
// próximo job com o mesmo UUID aplicaria outro perfil sob o mesmo nome. A decisão
// é composta (slug OU versao), e cada termo tem caso dos dois lados.
func TestObterRulesetPorIDRecusaProcedenciaDivergente(t *testing.T) {
	casos := []struct {
		nome    string
		comando string
		extra   []any
	}{
		{"jsonb_slug_divergente", "UPDATE rulesets SET definicao=jsonb_set(definicao,'{slug}',to_jsonb($2::text)) WHERE id=$1::uuid", []any{"outro-slug-" + uuid.NewString()}},
		{"coluna_slug_divergente", "UPDATE rulesets SET slug=$2 WHERE id=$1::uuid", []any{"outro-slug-" + uuid.NewString()}},
		{"jsonb_versao_divergente", "UPDATE rulesets SET definicao=jsonb_set(definicao,'{versao}',to_jsonb(9::int)) WHERE id=$1::uuid", nil},
		{"coluna_versao_divergente", "UPDATE rulesets SET versao=9 WHERE id=$1::uuid", nil},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			id := semearEObterID(t, perfilSeedCompleto())
			alterarUmaLinha(t, caso.comando, append([]any{id.String()}, caso.extra...)...)
			require.NoError(t, definicaoGravada(t, id).Validar(),
				"pré-condição: o JSON tem de continuar VÁLIDO, senão o caso provaria A11 e não a procedência")

			definicao, _, err := gerente.RulesetsConsulta().ObterPorID(context.Background(), id)

			require.Error(t, err)
			var aplicacao *errors.ErroAplicacao
			require.True(t, errors.Como(err, &aplicacao), "divergência coluna/JSON é corrupção (500), obtido %T", err)
			var validacao *errors.ErroValidacao
			assert.False(t, errors.Como(err, &validacao))
			var naoEncontrado *errors.ErroNaoEncontrado
			assert.False(t, errors.Como(err, &naoEncontrado), "a linha existe: divergência não é 404")
			assert.Zero(t, definicao)
		})
	}
}

// A13: regra 3 — o erro de contexto tem precedência e não vira 404.
func TestObterRulesetPorIDContextoCancelado(t *testing.T) {
	id := semearEObterID(t, perfilSeedCompleto())
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()

	_, _, err := gerente.RulesetsConsulta().ObterPorID(ctx, id)

	require.Error(t, err)
	assert.True(t, errors.E(err, context.Canceled), "contexto cancelado tem de ser identificável, obtido %v", err)
	var naoEncontrado *errors.ErroNaoEncontrado
	assert.False(t, errors.Como(err, &naoEncontrado), "ctx cancelado não pode virar ErroNaoEncontrado (regra 3)")
}

// A14: o teto no SQL, a única guarda que protege a memória do WORKER de uma
// linha gigante gravada por SQL direto ou por caminho de seed que não passe por
// infra/ruleset/carregar.go. O preenchimento vai num campo desconhecido, que A4
// garante ser ignorado, então acima/abaixo do teto só difere em TAMANHO.
//
// LIMITE DESTE TESTE: ele prova a RECUSA, não a não materialização do payload no
// processo — isso exigiria instrumentar o transporte do pgx e não é observável
// pela porta.
func TestObterRulesetPorIDTetoDeTamanhoNoSQL(t *testing.T) {
	const teto = 65536
	montar := func(t *testing.T, perfil ruleset.Definicao, enchimento int) []byte {
		t.Helper()
		base, err := json.Marshal(perfil)
		require.NoError(t, err)
		require.Positive(t, enchimento)
		return []byte(string(base[:len(base)-1]) + `,"preenchimento":"` + strings.Repeat("a", enchimento) + `"}`)
	}
	// O jsonb normaliza o texto, então o tamanho exato só é conhecido depois de
	// gravar: cada caractere ASCII de preenchimento vale 1 byte, logo uma única
	// correção acerta o alvo, e o require confirma.
	gravarComTamanhoExato := func(t *testing.T, perfil ruleset.Definicao, alvo int) uuid.UUID {
		t.Helper()
		enchimento := 1024
		id := inserirRulesetDireto(t, perfil.Slug, perfil.Versao, perfil.Nome, montar(t, perfil, enchimento))
		enchimento += alvo - octetosGravados(t, id)
		alterarUmaLinha(t, "UPDATE rulesets SET definicao=$2::jsonb WHERE id=$1::uuid", id.String(), string(montar(t, perfil, enchimento)))
		require.Equal(t, alvo, octetosGravados(t, id))
		return id
	}

	t.Run("exatamente_no_teto_e_lido", func(t *testing.T) {
		perfil := perfilSeedCompleto()
		id := gravarComTamanhoExato(t, perfil, teto)

		obtida, ativo, err := gerente.RulesetsConsulta().ObterPorID(context.Background(), id)

		require.NoError(t, err, "o teto é `acima de`, não `a partir de`")
		assert.Equal(t, perfil, obtida)
		assert.True(t, ativo)
	})

	t.Run("um_byte_acima_do_teto_recusado", func(t *testing.T) {
		perfil := perfilSeedCompleto()
		id := gravarComTamanhoExato(t, perfil, teto+1)
		require.NoError(t, definicaoGravada(t, id).Validar(),
			"pré-condição: a linha é válida e tem procedência coerente; só o tamanho a reprova")

		definicao, _, err := gerente.RulesetsConsulta().ObterPorID(context.Background(), id)

		require.Error(t, err)
		var aplicacao *errors.ErroAplicacao
		require.True(t, errors.Como(err, &aplicacao), "linha acima do teto é corrupção (500), obtido %T", err)
		var validacao *errors.ErroValidacao
		assert.False(t, errors.Como(err, &validacao))
		assert.Zero(t, definicao, "payload acima do teto não pode voltar pela porta")
	})
}

// ---------------------------------------------------------------------------
// A15 — os cinco campos silentes atravessam o jsonb como chave AUSENTE
//
// Prova que nil não vira {"fonte":null}: se a tag omitempty for esquecida, o
// jsonb muda, o checksum muda e o re-seed do MESMO v1 bate em ErroConflito
// contra uma versão imutável (ruleset.go:112-130).
// ---------------------------------------------------------------------------

func perfilABNT14724(t *testing.T) ruleset.Definicao {
	t.Helper()

	caminho := filepath.Join("..", "..", "..", "rulesets", "abnt-14724", "v1.yaml")
	conteudo, err := os.ReadFile(caminho)
	require.NoError(t, err, "A15: o perfil %s precisa existir", caminho)

	definicao, err := infraruleset.Carregar(conteudo)
	require.NoError(t, err, "A15: o perfil normativo precisa carregar")
	require.Nil(t, definicao.Corpo.Fonte, "pré-condição: os cinco campos precisam estar nil")
	require.Nil(t, definicao.Corpo.Alinhamento)
	require.Nil(t, definicao.Corpo.RecuoCM)
	require.Nil(t, definicao.Corpo.EspacoAntesPT)
	require.Nil(t, definicao.Corpo.EspacoDepoisPT)
	return definicao
}

func TestSemearPerfilSilenteRoundTripEReSeedIdempotente(t *testing.T) {
	ctx := context.Background()
	perfil := perfilABNT14724(t)

	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}))
	gravado := lerSeed(t, perfil)

	// O jsonb não pode ter as cinco chaves — nem com valor nulo.
	var corpo map[string]any
	require.NoError(t, json.Unmarshal([]byte(gravado.JSON), &corpo))
	corpoGravado, ok := corpo["corpo"].(map[string]any)
	require.True(t, ok, "A15: o jsonb precisa ter o objeto corpo")
	for _, chave := range []string{"fonte", "alinhamento", "recuo_cm", "espaco_antes_pt", "espaco_depois_pt"} {
		_, presente := corpoGravado[chave]
		assert.False(t, presente, "A15: %q tem de estar AUSENTE do jsonb, não nulo", chave)
	}
	assert.Equal(t, 12.0, corpoGravado["tamanho_pt"])
	assert.Equal(t, 1.5, corpoGravado["entrelinha"])

	// Round-trip pela porta de leitura.
	id, err := uuid.Parse(gravado.ID)
	require.NoError(t, err)
	// ObterPorID mora em ConsultaRulesetRepo e devolve (definicao, ativo, err).
	lido, ativo, err := gerente.RulesetsConsulta().ObterPorID(ctx, id)
	require.NoError(t, err)
	require.True(t, ativo, "linha recém-semeada tem ativo=true por DEFAULT")
	assert.Equal(t, perfil, lido, "A15: o round-trip devolve a definição idêntica")
	assert.Nil(t, lido.Corpo.Fonte, "A15: fonte volta nil, não string vazia")
	assert.Nil(t, lido.Corpo.Alinhamento)
	assert.Nil(t, lido.Corpo.RecuoCM, "A15: recuo volta nil, não ponteiro para 0")
	assert.Nil(t, lido.Corpo.EspacoAntesPT)
	assert.Nil(t, lido.Corpo.EspacoDepoisPT)

	// Re-seed do MESMO v1: idempotente, sem ErroConflito e sem UPDATE.
	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{perfil}),
		"A15: re-semear o mesmo v1 não pode conflitar com a versão imutável")
	assert.Equal(t, gravado, lerSeed(t, perfil), "A15: o re-seed não executa UPDATE")
	assert.Equal(t, 1, contarSeed(t, perfil.Slug))
}

// O catálogo mostra, de cada slug, só a versão ativa mais alta.
func TestListarDisponiveisDevolveAUltimaVersaoAtivaDeCadaSlug(t *testing.T) {
	ctx := context.Background()
	v1 := perfilSeed()
	v2, v3 := v1, v1
	v2.Versao, v3.Versao = 2, 3
	require.NoError(t, gerente.Rulesets().Semear(ctx, []ruleset.Definicao{v1, v2, v3}))
	_, err := bancoSQL.ExecContext(ctx, "UPDATE rulesets SET ativo=false WHERE slug=$1 AND versao=3", v1.Slug)
	require.NoError(t, err)

	perfis, err := gerente.RulesetsCatalogo().ListarDisponiveis(ctx)
	require.NoError(t, err)

	var doSlug []ruleset.Resumo
	for _, p := range perfis {
		if p.Slug == v1.Slug {
			doSlug = append(doSlug, p)
		}
	}
	require.Len(t, doSlug, 1)
	assert.Equal(t, 2, doSlug[0].Versao)
	assert.Equal(t, v1.Nome, doSlug[0].Nome)
	assert.Equal(t, v1.Fonte, doSlug[0].Fonte)
}
