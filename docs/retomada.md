# Retomada

## Checkpoint 25/12/2026 — F4 formatadores ABNT/APA: lista ABNT pronta (na main)

Pedido do usuário: formatadores até o DOCX, com fonte buscada na web. Regras e fontes em
`.agents/skills/normas-abnt/SKILL.md`: NBR 6023:2025 e 10520:2023 por guias de biblioteca
(secundária), APA 7 por dois guias oficiais.

Recortes, nesta ordem, cada um de ponta a ponta até o DOCX:
1. **Lista ABNT:** destaque do título certo (periódico, livro, obra após "In:"), ordem
   alfabética, espaço simples e alinhamento à esquerda. **O texto da entrada não muda**: o
   parser já lê ABNT, então só a ordem dos parágrafos e a formatação mudam. Entrada com
   `Revisar` não recebe destaque. Perfil novo `abnt-14724/v4.yaml` (v1 a v3 são imutáveis).
2. **Citações ABNT** no texto conforme a 10520:2023; a revista pode pedir maiúsculas.
3. **APA 7:** reescreve a entrada. Exige ler volume, número, editora e organizador (hoje
   literais) e tirar a caixa alta do sobrenome, que perde informação (McDonald, IBGE).

**Recorte 1 concluído**, spec `f4-lista-abnt-docx` (34 critérios, V1 a V7 passaram, com
`-race` e lint na versão final). Validador e segurança APROVAM; 151 mutações, as 9 que
sobraram são equivalentes ou deliberadas. Exemplo sintético aberto no Word: correto.
**Decisão do usuário:** a lista muda sem confirmação só com o título REFERÊNCIAS e o autor de
todas as entradas reconhecido; senão a lista inteira fica intacta.

Limites conhecidos, do mais visível ao menos:
- artigo com local ("Revista, Local, v. 1", a forma do guia) e página web saem sem negrito;
- campos do Zotero/Mendeley, numeração automática e alterações controladas travam a lista;
- "REFERÊNCIAS BIBLIOGRÁFICAS" e "7 REFERÊNCIAS" não abrem região;
- a API não avisa quando a lista ficou como estava;
- não rodados: integração com Postgres, PDF ponta a ponta, pico de memória do worker.

Deploy: atualizar todos os workers ANTES de `make seed` com o v4 e não voltar o binário depois.
O v4 ainda não foi semeado. Próximo: destaque do artigo com local, depois recorte 2.

ADR 0001 já admite reordenar blocos e reformatar referências como transformações declaradas.
CI verde em `0b4af61` (25/12), a primeira vez.

## Checkpoint 17/12/2026 — custos quadráticos da conferência (na main)

`GET /v1/documentos/{id}/conferencia` não tem mais custo quadrático conhecido:
`extrairCitacoes` usa `strings.Builder`; `conferirMaiusculas` e `conferirTabelasEFiguras`
deduplicam por mapa; `referencia.Cruzar` procura cada nome uma vez em um índice de sufixos
(`index/suffixarray`) das autorias. Este último era ALTO e foi achado pela segurança: com
5000 × 5000 nomes que quase casam levava 15 a 43 s (até 37 s com 4 bytes); agora 0,1 a 2,5 s.
Textos e situações dos achados não mudaram: saída igual à antiga em 200 mil documentos
(`Conferir`, antes do índice) e 200 mil cruzamentos aleatórios. Única diferença, decidida:
ocorrência sobreposta ("A A" em "BA A A") agora é encontrada, o que evita acusação falsa. Testes em `conferencia/custo_test.go`
(limite 5 s, pulados com `-short`): os sete casos falham no código antigo e passam com
`-race` em container (até 2,6 s). A guarda F4-7a (`referencia_test.go`) passou a aceitar o
import `index/suffixarray`. Segurança APROVA COM RESSALVA em 17/12 (terceira rodada), sem
ALTO aberto; a ressalva é a diferença acima.

Decisão: `Conferir` segue sem `context.Context`. O que resta é linear e passa dentro de
regexp e de `Cruzar`; quem ataca mantém a conexão aberta, então cancelar não o barra.

**Pendências:** MÉDIO, anterior a este recorte: memória sem teto, com `document.xml` de
60 MB `Conferir` leva 6 a 17 s e chega a +1,8 GB de heap e 271 MB de `detalhe`. Opções:
semáforo na rota e `mem_limit` no serviço api (não mudam contrato) ou teto de itens (muda
o texto do achado). `TestAnalisarCustoRepetido` (F4-6f) falha com `-race` sem `-short`, que é
como `make test` e o CI rodam: 5,5 s contra limite de 3 s, em container no Windows.

## Checkpoint 17/12/2026 — memória da conferência limitada (branch claude/elated-faraday-5ba3da, sem commit)

Resolve a pendência MÉDIA de memória do checkpoint acima, sem mudar contrato nem status HTTP.
`webservices.LimiteSimultaneo` (semáforo por canal, injetado em `NovoServicoConferencia`) deixa
no máximo `conferenciasSimultaneas = 2` (`cmd/api/main.go`) conferências lendo/extraindo/conferindo
ao mesmo tempo. A vaga é pega depois das checagens de revista, dono e formato (quem não pode
conferir não entra na fila) e antes de ler o arquivo; quem espera respeita o cancelamento do
`ctx` e volta com o erro de contexto. `mem_limit: 2500m` no serviço `api` do compose.

Medido em 17/12/2026 em container (cgroup v2, `golang:1.26`; zip → `ooxml.Paragrafos` →
`Conferir` com todas as regras, ~55 a 60 MB de texto, pior formato: tabelas distintas, 240 a
270 MB de `detalhe`): pico do cgroup 0,97 GB com 1 conferência, 1,64 GB com 2 (1,56 GB no formato
misto); 1,8g passa com 2, 1,5g morre por OOM com 2, 2500m morre com 6 simultâneas (sem o limite).
2500m = 1,64 GB + ~50% de folga para o resto da api. O relato antigo de +1,8 GB não se reproduziu
por conferência; o que importa é o teto por vaga. Mudou `conferenciasSimultaneas`, meça de novo.
Medição feita com harness descartável (não versionado); o valor fica documentado no compose.

Testes novos: `webservices/conferencia_limite_test.go` (limite segura a concorrência, vaga
devolvida em sucesso/erro de leitura/erro de extração, cancelar na espera retorna, contexto já
cancelado não adquire, liberar duas vezes devolve uma vaga, não-dono não ocupa vaga). Remover a
aquisição de `Conferir` faz dois deles falharem. `registrador` de `documento_test.go` ganhou mutex.

Limite conhecido: o semáforo é por processo, não por dono; uma sessão com várias abas pode ocupar
as duas vagas e atrasar as demais (nenhum status novo; espera até o cliente cancelar).

Segurança APROVA (17/12), sem CRÍTICO/ALTO. BAIXO aberto: cliente que desiste da fila vira 500 logado como Error (`esperar vaga: context canceled`), o que pode sujar alerta de 5xx; tratar `context.Canceled` em `TratarErro` é recorte próprio.

## Checkpoint 17/12/2026 — F4 parser de referências CONCLUÍDO (na main)

Entregue: `domain/referencia` (`Analisar`, `Cruzar`) e a conferência usando a estrutura no
lugar de `casa`. Spec `f4-parser-referencias` concluída, V1 a V7 passam em 17/12 (evidência
na spec), inclusive `-race -short` dos dois pacotes em container. Fuzz de 16/12 sem falha.

Validador APROVA e segurança APROVA (17/12), depois de corrigidos com teste antes: ano do
título em autor institucional (F4-5l), ISSN lido como ano (F4-3g), memória em `Cruzar`
(F4-6g). Pior caso medido em 17/12: 7,2 s para 5000 citações × 5000 referências.
Próximo: os custos preexistentes abaixo
(em sessão própria) e os formatadores ABNT/APA da F4.

Limites conhecidos: `BRASIL. Ministério da Saúde. Boletim, v. 51, 2020.` lê o órgão como
título sem marcar `Revisar`; "Dissertação de Mestrado, USP" com link sai Web, não Tese;
sigla que só aparece no título ou na editora não casa quando o autor tem vírgula; "Revista, Cidade, v. 1"
fica sem veículo e com `Revisar`. NBR 6023 segue sem fonte oficial: fixtures são formas usuais.

Decisões: na dúvida a entrada sai literal com `Revisar`; sem ano extraído, qualquer ano
do texto casa (não acusar por falha do parser); `______.` não herda o autor anterior.

**Custos preexistentes** de 16/12: resolvidos, ver o checkpoint acima.

Frontend em 16/12 (`npm run lint`, `typecheck`, `npx vitest run`): limpo, 42 testes.
`npm audit` aponta 6 vulnerabilidades (vite crítica, undici e source-map-js altas), não tratadas.

Pendências herdadas da spec `f3-reenfileiramento-com-dono` (texto integral em
`git show 954b84a:docs/spec-ativa.json`): TOCTOU da guarda, formatar com CDM antigo
após falha, `MarcarFalha` que falha deixa o documento preso, tetos por dono (F7).

## Checkpoint 15/12/2026 — revistas como dados + teste de rota (branch conferencia-revista, sem commit)

Revista deixou de ser código: `backend/revistas/*.yaml` (go:embed) → `infra/revistas.Carregar`
→ `conferencia.Catalogo` (valida slug, limites, tipo de regra, repetição). `Conferir` roda só
as regras declaradas. Teste de rota em `webrotas/revistas/revistas_test.go` (404 igual para
terceiro/ausente, 400 revista/id inválidos, `regras` não vaza no JSON). Revisões validador e
seguranca pedidas em 15/12: ver achados no fim desta sessão. Medido: go vet e go test de
domain/application/rotas/infra-revistas/arquitetura/cmd-api passam (rulesetctl não compila
no Windows: syscall.O_DIRECTORY, anterior a esta mudança).

## Checkpoint 14/12/2026 — conferência de revista (branch conferencia-revista, sem commit; testado)

`domain/conferencia` (exigências da Mercator em código), `ooxml.Paragrafos`,
`GET /v1/revistas`, `GET /v1/documentos/{id}/conferencia`, painel
`ConferenciaDeRevista`. Mercator não define layout: não há ruleset dela.
Medido 14/12: go test ./internal/... ./cmd/api; lint, typecheck e 42 testes do
front; fluxo pelo compose com um artigo real.
Falta: spec em spec-ativa.json, validador/seguranca, teste de rota.
Não conferido: dpi de figuras, autoria, negrito nas referências, conta de
tabelas. Arquivos do artigo do usuário ficam em Downloads, nunca no repo.

## Checkpoint 13/12/2026 — desenho do frontend implementado

Branch `front-desenho`: passos, radios de perfil, etapas do job, "Aplicado/Confira
voce", preview do PDF formatado, foco visivel, movimento reduzivel. Medido: lint,
typecheck e 41 testes; tela no desktop e em 375 px pelo compose. Sem leitor de
tela nem Chrome/Firefox reais.

Testes de 13/12: `go test -tags integration ./... -race` (golang:1.26,
`--network host`) passou em tudo menos storage e pdfconv (timeout de ambiente:
eles fixam 127.0.0.1). Os dois passaram no Windows com `-tags integration` sem
`-race` (sem gcc) e com `-race` so unitarios. Tela: contraste minimo 4,55, alvos
>= 44 px, teclado completo, Chrome 158. Corrigido: foco sumia apos Formatar;
andamento nao era anunciado. Falta: ouvir com leitor de tela e testar Firefox.

## Checkpoint 13/12/2026 — criterios e mockup

`docs/criterios-frontend.md` (regra 14 do CLAUDE.md) e mockup em
`docs/design/mockup-frontend.html`, aguardando aprovacao; React nao alterado.
Pesquisado: Perspectiva/UFSC pede A4, margens 2,5, Times 12, 1,5, resumo
200-250 palavras, 3 palavras-chave, 13-25 paginas, NBR 10520/6023
(https://periodicos.ufsc.br/index.php/perspectiva/diretrizes, sem data).
Perfil ainda nao criado.

## Checkpoint 13/12/2026 — titulos do Word em portugues

Branch `f2-estilos-portugues`. `ooxml/blocos.go` reconhece `Ttulo` e `TtuloN`
(com sufixo `user` do LibreOffice) alem de `Title`/`HeadingN`; encerra o achado do
checkpoint abaixo. Medido: `go test ./internal/...` ok; no compose, o documento do
Word saiu com os dois titulos como secao 1 e sem formato de corpo. Analise antiga
guarda a classificacao antiga: reanalisar. Outros idiomas de Word seguem sem
reconhecimento.

## Checkpoint 13/12/2026 — numeração de página

Branch `f3-numeracao-pagina`. `pagina.numeracao` (opcional) + `abnt-14724/v3.yaml`
(2 cm do topo; 10 pt e escolha do perfil, a norma so pede menor). `ooxml/numeracao.go`
cria o cabecalho se nenhuma secao tem cabecalho/rodape. Limite: numera desde a 1a
pagina (CDM nao distingue pre-textuais). Medido: `go test ./internal/...` ok; DOCX
criado no Word, formatado pelo compose e reaberto no Word sem reparo: margens
3/2/3/2, cabecalho a 2 cm, campo PAGE a direita, numeros 1 e 2 vistos na tela.
**Achado aberto:** `Ttulo1` (Word em portugues) nao e reconhecido como secao
(`nivelDeSecao` so le `Heading`); titulo sem numero recebe formato de corpo.

## Checkpoint 13/12/2026 — propriedades fora de ordem

Branch `f3-ordem-propriedades`. `infra/ooxml/ordem.go`: `AplicarPlano` reordena
`pPr`/`rPr` dos paragrafos alvo antes dos mutadores; desconhecido, repetido, outro
namespace e texto solto seguem recusados. Encerra o achado do
`artigo-desformatado.docx`. Medido: `go test ./internal/...` ok; no compose, analisar
e formatar a fixture concluiu (DOCX 5547, PDF 106894). Sem revisao independente.
Nao conferido: abrir o DOCX no Word.

## Checkpoint 13/12/2026 — tela de formatação

Branch `f3-tela-formatacao`. `GET /v1/rulesets` (ultima versao ativa de cada
slug) e `FormatacaoDeDocumento.tsx`: escolhe perfil, analisa so se preciso,
formata, reenfileira job que falhou, baixa DOCX e PDF. Medido: integracao de
data/postgres ok; `go test ./internal/application/... ./internal/rotas/...` ok;
front lint limpo e 40 testes; compose: DOCX 200 8825 e PDF 200 107426 pela tela.
Sem revisao independente; suite Go global e -race nao rodados neste recorte.
Fora: escolher na lista um documento ja enviado; corrigir a estrutura na tela.

## Checkpoint 13/12/2026 — preview na tela: CORRIGIDO

No navegador interno (Chromium), envio e lista funcionam e o iframe recebe a URL publica, mas fica em branco: `ERR_BLOCKED_BY_CLIENT` por causa de `sandbox="allow-same-origin"` em `PreviewDeDocumento.tsx`. Removido por decisao do usuario; conferido na tela, lint/typecheck/38 testes do front ok. Chrome/Edge/Firefox reais nao testados.

## Checkpoint 13/12/2026 — URL assinada com endereço público

`STORAGE_ENDPOINT_PUBLICO` (opcional) é usado só para assinar; compose define `http://127.0.0.1:9000`. Medido em 13/12: `go test ./internal/...` sem FAIL; no compose, DOCX, PDF formatado e preview baixaram direto (200). Frontend no navegador não testado.

## Checkpoint 13/12/2026 — PDF do documento formatado

O job de formatar converte o DOCX formatado em PDF antes de gravar; falha de conversão derruba o job. `GET .../formatado` devolve `url_pdf` (ausente em jobs antigos, sem backfill). Medido em 13/12: `go test ./internal/...` sem FAIL; compose: download de DOCX e PDF ok; validador APROVA. Integração de postgres e storage PASS; sem -race neste recorte. Débito: sidecar saturado agora derruba também o DOCX.

## Checkpoint 13/12/2026 — MinIO trocada por SeaweedFS

Compose (servico `s3`, imagem por digest, `deploy/seaweedfs/s3.json`) e harness de storage. Medido em 13/12: `go test -tags=integration ./internal/infra/storage` todos PASS (inclui bucket nao publico); compose do repo: prontidao 200, anonimo 403, upload, analisar, formatar v2, download e preview PDF ok. Volume antigo `minio_dados` nao e migrado. Comentarios de s3.go ainda citam MinIO ao explicar checksum/path style.

## Checkpoint 13/12/2026 — ponta a ponta pela API com o v2: PASSOU

Ambiente compose com SeaweedFS no lugar do MinIO (override temporario, fora do repo). Migrations, seed de v1 e v2, upload, analisar, formatar (v2), download: tudo ok. No DOCX baixado: citacao 240, 17 paragrafos de corpo 360, margens 3/2 cm, texto identico, so document.xml mudou. POST analisar apos concluida criou job novo; GET de job sem cookie deu 404. Volumes removidos ao fim. **Nao coberto:** PDF do formatado (a API entrega so DOCX), reenfileirar de job falhado (coberto pela integracao), frontend.

## Checkpoint 13/12/2026 — ponta a ponta do v2 (so o motor)

`artigo-real-libreoffice.docx` + um paragrafo `Quote`, por AnalisarEstrutura → Planejar(v2) → AplicarPlano → Salvar (teste temporario, removido): citacao 240, 17 paragrafos de corpo 360, margens 3/2 cm, texto identico, so `word/document.xml` mudou. **Nao coberto:** HTTP, worker, storage, PDF, seed no banco.

**Achados:** (1) `make up` nao sobe em maquina limpa: `minio/minio` e `minio/mc` recusam pull anonimo (Docker Hub e quay.io, inclusive o digest do s3_integration_test). (2) `testdata/artigo-desformatado.docx` e recusado pelo AplicarPlano (v1 e v2): `w:b`/`w:i` depois de `w:sz` no `rPr`; reordenando, aplica.

## Checkpoint 13/12/2026 — `abnt-14724/v2.yaml` criado

Perfil v2 = v1 + espaço simples em citação, referência, legenda e nota (§5.2). Sem código de produção e sem migrar o CDM (decisão do usuário). Medido em 13/12: `gofmt` limpo, `go test ./internal/infra/ruleset ./internal/domain/...` ok, `rulesetctl validar` em container: 2 rulesets validados. **Não semeado em banco.** Débitos: TOCTOU da guarda de reenfileiramento; referência/legenda só após confirmação do dono.

## Checkpoint 12/12/2026 — `f3-reenfileiramento-com-dono` CONCLUIDO, na main

C1-C7 implementados pelo codador; contrato-api.md atualizado. Medido em 12/12, dir `backend`, sem -race: build/vet/gofmt limpos (excluindo cmd/rulesetctl e internal/arquitetura, so testes) e `go test ./... -count=1 -shuffle=on` sem FAIL exceto cmd/rulesetctl (debito Windows preexistente). `go vet -tags=integration ./internal/data/...` ok. Validador e seguranca APROVAM o delta (seguranca: um MEDIO de TOCTOU residual na guarda, registrado em pendencias da spec). **V7 passou** em 12/12 (Docker Desktop, SVM ligado na BIOS): integracao postgres ok, A1-A3 PASS. **-race passou** em 12/12 em container golang:1.26 (unitarios: 35 pacotes ok; integracao postgres: 119 PASS). Na maquina Windows, rodar -race assim: `docker run --rm -v <repo>:/src:ro -w /src/backend golang:1.26 go test ./... -race`; integracao pede `--network host` e o socket do Docker. -race nao detecta o TOCTOU de banco da guarda (pendencia da spec). Proximo: o `v2.yaml` (migracao do CDM) fica desbloqueado pela reanalise.

---

Atualizado em 24/10/2026 (sessão de ambiente; o recorte é de 17/10).
Recorte `f3-mutadores-por-papel` **CONCLUÍDO**.
A máquina das exceções de espaçamento simples da §5.2 existe; **nenhum perfil a
declara**, então a saída de produção não mudou. Próximo passo é o `v2.yaml`.

Em 24/10 nada de produção foi alterado: a sessão só destravou os portões da
regra 10 na máquina Windows e remediu a suíte. Ver **Ambiente da máquina
Windows** abaixo.

## O que ficou pronto

- **Piso de autorização** em `formatador.Planejar` (C3): só muta bloco de origem
  `OrigemEstiloDocx` (o documento declarou) ou `OrigemUsuario` (o humano
  confirmou). Região 0,6, recuo 0,5 e regra textual 0,8 **não** autorizam.
  Decisão do usuário. Confiança não entra na condição.
- **`Plano.EntrelinhaPorPapel []GrupoEntrelinha`**, fatia ordenada por
  `Papel.String()`, sem grupo vazio, disjunta de `ReferenciasCorpo` por teorema
  de `Planejar`. `AplicarPlano` apensa uma etapa por grupo **ao fim**.
- **`entrelinha_por_papel`** em `ruleset.Definicao` e no `_schema.json`, com
  **lista branca literal**: só `citacao`, `referencia`, `legenda`,
  `nota_rodape`. Validação em **duas passadas** (lista branca inteira antes das
  medidas, chaves ordenadas) para o campo do 400 ser determinístico.
- **C1**: o caminho do recuo passa a emitir `OrigemHeuristica`; estilo nomeado e
  `w:tbl` seguem `OrigemEstiloDocx`. Sem isso o piso autorizaria o palpite
  geométrico de 0,5 — o oposto da decisão.
- **Invariante `Tabela` ⟺ `w:tbl`**, vedada nas três fontes: `estrutura.go`
  recusa transição de/para `Tabela` (C5), e `fallback.go` recusa `Tabela` como
  julgamento **e** exclui bloco `Tabela` dos candidatos (C6, duas pontas).

## Evidência real — 17/10/2026, dir `backend`

| Comando | Resultado |
|---|---|
| `go build ./... && go vet ./... && go vet -tags=integration ./... && gofmt -l .` | exit 0, sem saída |
| `golangci-lint run ./...` | `0 issues.` |
| `go test ./... -race -count=1 -shuffle=on` | nenhuma linha `FAIL` |
| `go run ./cmd/rulesetctl validar --dir rulesets` | `1 ruleset(s) validado(s)`, exit 0 |
| focais V1/V2/V6 | verdes · formatador 93,8% · ruleset 98,8% · cdm 94,6% · documento/service 95,8% · infra/ruleset 82,8% |

Cobertura é de **statements**, não de condições. Integração não executada (o
recorte não toca `data/postgres`); para rodar, Podman, conforme
`backend/migrations/README.md:13-27`.

Revisões: validador **APROVA COM RESSALVA** (quatro rodadas de pré-auditoria,
uma REPROVA no meio, mais a revisão do delta); segurança **APROVA COM RESSALVA**,
sem achado crítico ou alto.

**`V4` é verde e não cobre o que parece cobrir:** nenhum perfil declara a chave
nova, porque `abnt-14724/v1.yaml` é imutável. Quem exercita o schema é A14, por
YAML inline, dentro de V6.

## O brick: bug vivo que a pré-auditoria encontrou

`estrutura.go` reclassificava **sem restrição de papel**. No código já empurrado,
marcar o ordinal de um `w:tbl` como `paragrafo` punha o bloco em
`ReferenciasCorpo`, `alinhamento.go:70` recusava alvo que não é `w:p`, o job
falhava — e como `ChaveIdempotencia = SHA1(documentoID, rulesetID)` e a fila só
reivindica `pendente`, o par (documento, perfil) travava **permanentemente**.

C5 fecha a porta para estados novos. **A guarda é forward-only:** linha de
`cdm_jsonb` já gravada com `paragrafo` num `w:tbl` continua falhando, e desfazer
exigiria marcar o ordinal de volta como `tabela` — que é o que C5 agora recusa.
Reparo depende da migração do `cdm_jsonb` ou do reenfileiramento com escopo de
dono (F7).

## Lições registradas, as duas sobre medir e não afirmar

1. **"Nasceu verde" ≠ "mata mutante".** Dois critérios desta spec nasceram
   **infalsificáveis**: um afirmava blindar um mutante num cenário sem nenhum
   bloco `OrigemLLM`; o outro (A18, que eu pedi) tinha um grupo só, sendo ele o
   que falha, então uma etapa que valide antes de escrever nunca vazaria. É o
   mesmo padrão do A19 do recorte anterior, agora reconhecido duas vezes — o
   hábito é escrever "este critério blinda X" sem o mutante na mão.
2. **Cobertura de condição não aparece na de statement.** Os dois pinos finais
   deixaram a cobertura de V1 **idêntica**, porque não acrescentam statement,
   só condição. Regra 12 em forma mensurável.

Mais duas de processo, minhas: **`head` numa varredura de verificação não é
verificação** (afirmei que um arquivo estava limpo olhando 20 das 69
ocorrências; havia um quarto teste mentindo), e **documentação de API é onde
inventar comportamento sai mais caro** (escrevi um 400 que a API não emite, e
inventei "telas administrativas" para justificá-lo).

## Próximo recorte — `abnt-14724/v2.yaml`

Declarar as exceções da §5.2 no perfil normativo. **É o que torna este recorte
observável em produção.** Pré-condições bloqueantes, todas em
`docs/estado-do-backend.md`:

1. **Migrar o CDM persistido.** Linhas de `cdm_jsonb` carregam o palpite de
   recuo com `OrigemEstiloDocx` e podem carregar `Tabela` em `w:p` gravado antes
   da vedação; `VersaoFormatoCDM` segue 1. O piso não vale para documento
   analisado antes do deploy, e **qualquer bump precisa carregar a vedação**.
2. **Herdar por escrito a direção do erro do proxy:** `cdm.Citacao` por estilo
   nomeado não distingue citação longa de curta, e a §5.2 pede espaço simples só
   acima de três linhas — contagem de linhas renderizadas, que o motor não
   calcula. O proxy **super-aplica**.
3. Lembrar que **arquivo semeado é imutável**: errar a forma agora custa um
   `v3.yaml`.

## Débitos abertos (todos em `docs/estado-do-backend.md`, Pendências abertas)

Deste recorte: a guarda forward-only de `Tabela`; a invariante `Tabela` ⟺
`w:tbl` sustentada **por construção**, sem check em runtime, com os quatro
escritores nomeados no contrato (um quinto reabre C5 e C6); o limite de A18, que
só é falsificável porque nenhuma etapa anterior aos grupos substitui a parte
incondicionalmente (`pagina.go:54`, `alinhamento.go:104`, `tipografia.go:109`);
CPU 6+k passes por job; e o custo de qualidade de reprovar o lote inteiro quando
um julgamento traz `Tabela` (até 31 reclassificações legítimas viram
`acaoRevisar`).

Anteriores, que seguem valendo: `abrirDocumentoPrincipal` sem `io.LimitReader`
(MÉDIO preexistente, até 250 MiB por job); sem teto de job por dono e sem
deadline por job (F7); job em `executando` sem lease nem reclaim; checksum do
ruleset nunca verificado; SSRF em `Fonte`; `envolverPostgres` vazando
usuário/banco/endereço; a mutação sobrevivente em `definicao.go` que reporta
campo `"corpo"` para `EspacoAntesPT` e `EspacoDepoisPT`; `MargensComplementares{}`
materializando cabeçalho/rodapé zero quando `pgMar` está ausente; `Citacao`
dentro de região deixando a região aberta; e `regioes[emCaixaAlta]` consultado
antes de verificar papel.

## Normas: o que falta de fonte

**NBR 10520** (citações) e **NBR 6023** (referências) seguem sem fonte oficial na
skill `normas-abnt`, e a §5.2.1 diz "fonte menor" sem número. **Nenhum valor
inferido entrou em spec ou perfil.** Numeração de página (§5.3) exige mutar
cabeçalho, que o motor não toca. O `fonte` do `v1.yaml` aponta para a página
inicial do catálogo da ABNT, não para o registro individual.

## Ambiente da máquina Windows — medido em 24/10/2026

Os três portões da regra 10 **não rodavam** nesta máquina, por motivos de
ambiente e não de código. Dois foram corrigidos; um fica como débito.

| Portão | Antes de 24/10 | Agora |
|---|---|---|
| `gofmt -l .` | listava **todos** os 186 `.go` | **limpo**, sem saída |
| `go build` / `go vet` | `go: go.mod requires go >= 1.26.0 (running go 1.24.2)` | `go vet` exit 0 |
| `go test -race` | `-race requires cgo` | **indisponível** (sem compilador C) |

**O que foi corrigido, e como.**

1. **`.gitattributes` com `* text=auto eol=lf`** (commit `a814a53`). A causa era
   `core.autocrlf=true` **sem** `.gitattributes`: o checkout vinha em CRLF e
   `gofmt` recusa CRLF, então o portão listava o repositório inteiro. O índice
   do git já guardava LF, então `git add --renormalize .` não mexeu em nenhum
   arquivo — só o working tree estava em CRLF, e foi refeito com
   `git rm --cached -r . && git reset --hard`. `*.docx` marcado `binary`, pelas
   duas fixtures de `backend/testdata`.
2. **`go env -w GOTOOLCHAIN=auto`** (configuração da máquina, fora do repo). O
   valor era `local`, o que impedia o Go de buscar a 1.26.0 que o `go.mod`
   exige tendo só a 1.24.2 instalada.

**Medição de 24/10, dir `backend`,** com `cmd/rulesetctl` excluído da lista de
pacotes (ver débito abaixo):

| Comando | Resultado |
|---|---|
| `gofmt -l .` | exit 0, **sem saída** |
| `go vet $(go list ./... \| grep -v cmd/rulesetctl)` | exit 0 |
| `go test $(go list ./... \| grep -v cmd/rulesetctl) -count=1 -shuffle=on` | **33 pacotes `ok`, zero `FAIL`**, exit 0 |

**Limites desta medição, que não são os da evidência de 17/10:** rodou **sem
`-race`**, sem `-tags=integration`, sem `golangci-lint`, sem
`rulesetctl validar` e sem os testes de `cmd/rulesetctl`. Não substitui as
medições de 17/10 — que foram feitas em ambiente com Go 1.26 e cgo — e não é
evidência nova sobre corrida de dados.

**Débito novo de ambiente: `cmd/rulesetctl` não compila no Windows.**
`cmd/rulesetctl/main.go:172` usa `syscall.O_DIRECTORY|syscall.O_NONBLOCK` em
`diretoriosConfinados.Open`, e nenhuma das duas constantes existe em
`syscall` no Windows. Consequência: `go build ./...` e `go vet ./...` **sem
filtro** falham aqui, e `rulesetctl validar/semear` não roda local. É o caminho
de travessia confinada por `os.Root` já auditado por segurança, então separá-lo
por build tag (hardening no Unix, `O_RDONLY` simples no Windows) foi
**deliberadamente adiado** para recorte próprio — decisão do usuário em 24/10 —
em vez de correção incidental. O build de produção é container Linux e não é
afetado.

**`go test -race` é inalcançável nesta máquina:** `-race` exige cgo e não há
`gcc` nem `clang` no PATH. Quem precisar de `-race` roda em container ou
instala um compilador C.

## Estado do Git

Em 24/10: `git pull --ff-only` trouxe três commits (`b1130ce..ff05777`), árvore
limpa, e **`a814a53` (o `.gitattributes`) está LOCAL, ainda não empurrado**.

**`main` está atualizada e empurrada** (`2144275`, merge de
`f3-motor-e-gate-de-ruleset`), e a branch segue em `f45f470`, também empurrada.
Nada pendente de push, árvore limpa, nenhum PR aberto.

Atenção para quem retomar em outra IDE: a `main` recebeu, por outro caminho, os
dois commits anteriores deste trabalho com **hashes diferentes** (`b1130ce` e
`20a0eb8`, mais o merge do PR #1 em `6555a70`) — conteúdo equivalente aos locais
`a2e027a` e `6ad0e79`. O merge saiu limpo porque a única diferença real era o
recorte dos mutadores; se aparecer divergência de histórico, é essa.

## Agentes e quota

Nenhum agente ativo. Investigador, testador, codador, validador e segurança
foram usados e encerrados. Quota: consultar antes de abrir o próximo recorte —
não abrir novo por volta de 80%, parar em ponto seguro perto de 90%.
