---
name: normas-abnt
description: Valores exatos de norma ABNT/APA para formatação de documento acadêmico — margens, corpo, entrelinha, ordem de seções, conversão de unidade. Use sempre que a tarefa tocar formatação ou revisão de norma.
---

# Normas de formatação acadêmica

## Regra de ouro

**Nunca invente um valor de norma.** Se a fonte oficial não foi consultada, o
valor é uma **pendência para o usuário**, não um palpite. Um número errado aqui
não quebra teste — ele sai num artigo submetido e volta rejeitado.

---

## Conversão de unidade (verificável por aritmética)

O OOXML não guarda centímetro. Toda medida da norma tem que ser convertida antes
de virar atributo XML.

| De | Para | Fator | Origem |
|---|---|---|---|
| 1 polegada | twips | **1440** | definição do twip (1/1440 pol) |
| 1 cm | twips | **566,93** | 1440 ÷ 2,54 |
| 1 pt | twips | **20** | 1440 ÷ 72 |
| 1 polegada | EMU | **914400** | definição do EMU |
| 1 cm | EMU | **360000** | 914400 ÷ 2,54 |

**Onde cada unidade aparece:**

- `w:pgMar` (margens) e `w:pgSz` (tamanho de página) — **twips**.
- `w:ind` (recuo) e `w:spacing` (`w:before`, `w:after`, `w:line`) — **twips**.
- `w:sz` e `w:szCs` (corpo da fonte) — **meio-ponto**. Fonte 12pt é `w:val="24"`.
- Dimensão de imagem (`wp:extent`) — **EMU**.

**Arredondamento é parte do contrato, não detalhe.** 3cm = 1700,79 twips; o valor
gravado tem que ser inteiro. Fixe a regra de arredondamento no VO de unidade e
cubra com teste, senão dois caminhos de código produzem margens diferentes para a
mesma norma.

---

## Entrelinha (`w:spacing`)

`w:line` depende de `w:lineRule`:

- `w:lineRule="auto"` — `w:line` é múltiplo de 240. Simples = 240, 1,5 = 360,
  duplo = 480.
- `w:lineRule="exact"` / `"atLeast"` — `w:line` é em twips absolutos.

Confundir os dois é o erro clássico: entrelinha 1,5 gravada como `360` com
`lineRule="exact"` vira 18pt fixos, não 1,5 linha.

---

## ABNT NBR 14724 — apresentação de trabalhos acadêmicos

> **PREENCHIDA em 12/10/2026** a partir de `ABNT NBR 14724:2024`, PDF fornecido
> pelo usuário. Seção citada em cada linha. Valores em twips conferidos pela
> tabela de conversão acima.

| Item | Valor | Fonte |
|---|---|---|
| Formato do papel | **A4, 21 cm × 29,7 cm** = 11906 × 16838 twips | §5.1, "deve ser utilizado papel branco ou reciclado, no formato A4 (21 cm × 29,7 cm)" |
| Margem superior | **3 cm** = 1701 twips | §5.1, "para o anverso: esquerda e superior de 3 cm" |
| Margem inferior | **2 cm** = 1134 twips | §5.1, "direita e inferior de 2 cm" |
| Margem esquerda/interna | **3 cm** = 1701 twips | §5.1 (anverso) |
| Margem direita/externa | **2 cm** = 1134 twips | §5.1 (anverso) |
| Margens no VERSO (anverso e verso) | direita e superior 3 cm; esquerda e inferior 2 cm | §5.1 alínea b) |
| Corpo do texto | **12** (`w:sz` = 24 meio-pontos) | §5.1, "Recomenda-se... a fonte tamanho 12 para todo o texto" — é RECOMENDAÇÃO, não obrigação |
| Entrelinha do corpo | **1,5** (`w:line`=360, `w:lineRule="auto"`) | §5.2, "espaçamento 1,5 entre as linhas" |
| Em espaço SIMPLES (exceções) | citações diretas com mais de três linhas, notas de rodapé, referências, títulos de ilustrações e tabelas, fontes e legendas, natureza do trabalho | §5.2 |
| Referências entre si | separadas por um espaço simples em branco | §5.2 |
| Nota de rodapé | dentro das margens; separada do texto por espaço simples e **filete de 5 cm** a partir da margem esquerda; **fonte menor**; alinhada a partir da 2ª linha abaixo da 1ª letra | §5.2.1 |
| Numeração de página | **canto superior direito**, a **2 cm da borda superior**, último algarismo a **2 cm da borda direita**; em algarismos arábicos, a partir da 1ª folha textual; pré-textuais contadas e não numeradas | §5.3 |
| Numeração progressiva | remete à **ABNT NBR 6024** | §5.4 |
| Citações | remetem à **ABNT NBR 10520** | §5.5 |

### O que esta norma NÃO especifica — e por isso NÃO pode ser inventado

Verificado por busca no documento inteiro, não por ausência de memória:

| Item | Situação |
|---|---|
| **Família da fonte** | A norma diz apenas "fonte tamanho 12". `grep -ci "times new roman"` no PDF = **0**; nenhuma menção a Arial ou a qualquer família. "Times New Roman 12" é CONVENÇÃO de mercado e de regimentos institucionais, **não** requisito da 14724:2024. |
| **Recuo de primeira linha de parágrafo** | `grep -ci "recuo"` no documento inteiro = **0**. O valor de 1,25 cm que circula amplamente **não vem desta norma**. |
| **Recuo de citação longa (4 cm)** | Não está aqui; §5.5 remete à **NBR 10520**. |
| **Alinhamento do corpo (justificado)** | Não especificado. "Alinhado à esquerda" aparece só para indicativo de seção (§5.2.2). Justificar é convenção. |
| **Tamanho exato da fonte menor** | §5.1 e §5.2.1 dizem "tamanho menor e uniforme" e "fonte menor", sem número. |
| **Espaço antes/depois de parágrafo** | Não especificado. |
| **Ordem das seções** | Está na norma como estrutura (pré-textuais, textuais, pós-textuais), mas não como tabela de formatação; ver o corpo da norma se o recorte precisar. |

**Consequência prática para o ruleset:** `ruleset.Definicao` exige `Corpo.Fonte`,
`Corpo.RecuoCM` e `Corpo.Alinhamento`, que a norma NÃO define. Esses três são
escolha **institucional** de quem submete — regimento do programa ou diretriz do
periódico —, e um perfil que os preencha NÃO pode alegar que o valor é
normativo. Perguntar ao usuário, nunca derivar.

## ABNT NBR 6023:2025 (referências) e NBR 10520:2023 (citações)

> Lido em 25/12/2026. **Fonte secundária:** guias de bibliotecas universitárias, não o
> texto da norma, que a ABNT vende. Um perfil que use estes valores declara o guia como
> fonte, não "conforme a norma". Item que nenhum guia diz é pendência.

Fontes: **[UFU]** Elaboração de referências, ABNT NBR 6023/2025, slides, jul. 2025
(bibliotecas.ufu.br, `referencias_julho_25_1.pdf`; o número é o do slide) · **[ECA]**
NBR 6023 Atualização 2025, ECA/USP (eca.usp.br, `NBR 6023_2025.pdf`) · **[UFC]** Guia de
citações 2025, UFC (biblioteca.ufc.br, `guianormalizacaocitacoes2025.pdf`; número de seção).

### Referências

| Item | Regra | Fonte |
|---|---|---|
| Edição vigente | 3ª edição, 2025 | [UFU] 46 |
| Autor | SOBRENOME em maiúsculas, vírgula, prenome por extenso ou abreviado | [UFU] 5 |
| Vários autores | separados por "; " | [UFU] 8 |
| Quatro ou mais | convém indicar todos; é **permitido** só o primeiro + "et al." | [UFU] 8-9 |
| Responsável por coletânea | "(org.)", no singular e em minúsculas, mesmo havendo vários | [UFU] 17 |
| Sem autoria | entrada pelo título, primeira palavra em maiúsculas (com artigo/monossílabo) e **sem** destaque | [UFU] 10 |
| Destaque | negrito, itálico ou sublinhado, à escolha e **uniforme**; subtítulo fica fora, após ":" | [UFU] 11 |
| O que se destaca | livro, tese: título da obra · capítulo: título da obra depois de "In:" · artigo: título do **periódico** | [UFU] 11, 18, 21 |
| Livro | AUTOR. Título: subtítulo. edição. Local: Editora, data. | [UFU] 16 |
| Capítulo | AUTOR. Título. In: AUTOR. Título da obra: subtítulo. edição. Local: Editora, data. páginas | [UFU] 18 |
| Artigo | AUTOR. Título. Periódico, Local, v., n., p., data. | [UFU] 21 |
| Tese, TCC | AUTOR. Título. Ano de entrega. Tipo (Grau) – Vínculo, local, ano. | [UFU] 20 |
| Página de site | AUTOR. Título. Nome do site, Local, data. | [UFU] 36 |
| Meio eletrônico | "DOI: …", depois "Disponível em: URL. Acesso em: data." | [UFU] 22-23, [ECA] 7.7.6 |
| Sem local / sem editora | [S. l.] / [s. n.]; os dois: [S. l.: s. n.] | [UFU] 13-14 |
| Data | sempre há data; na falta, aproximada: [2018?], [2017], [ca. 2015], [200-], [201-?] | [UFU] 15 |
| Lista | espaço simples, alinhada à **esquerda**, uma linha simples em branco entre entradas | [UFU] 44 |
| Ordem | alfabética, no sistema autor-data | [UFU] 43 |

**Não consta nos guias:** traço "______." para autor repetido (o exemplo [UFU] 45 repete o
nome por extenso), "[s.d.]", desempate da ordem alfabética, tratamento de acento e hífen
na ordenação. Não inventar.

### Citações no texto (autor-data)

| Item | Regra | Fonte |
|---|---|---|
| Caixa do nome | maiúsculas/minúsculas **também entre parênteses**: (Silva, 2020). A forma (SILVA, 2020) é da edição de 2002 | [UFC] 3.1 |
| Instituição | nome em maiúsculas/minúsculas | [UFC] 3.1 |
| Dois ou três autores | entre parênteses, "; "; na frase, vírgula e "e" | [UFC] 3.1.1 |
| Mais de três | todos, ou o primeiro + "et al."; padronizar no documento | [UFC] 3.1.1.5 |
| Mesmo autor e ano | letra minúscula após o ano, sem espaço: 2021a | [UFC] 3.1.1.7 |
| Várias obras | separadas por "; "; ordem alfabética é recomendação | [UFC] 3.1.1 |
| Página | (Silva, 2020, p. 10); obrigatória na direta, opcional na indireta | [UFC] 2, 3.1 |
| apud | (Eco, 1983, p. 121 apud Koche, 2009, p. 147) | [UFC] 2.3.3 |

A diretriz da **revista** prevalece: a Mercator pede maiúsculas entre parênteses.

## APA 7

> Lido em 25/12/2026. Fonte **oficial**: guias da APA (apastyle.apa.org,
> `instructional-aids/`): **[RG]** `reference-guide.pdf` e **[RE]** `reference-examples.pdf`,
> que remetem às seções 10.1 a 10.16 do Publication Manual.

| Item | Regra | Fonte |
|---|---|---|
| Autor | Sobrenome, vírgula, iniciais com espaço: "Silva, A. B." | [RG] |
| Vários autores | vírgula e "&" antes do último | [RG], [RE] |
| Ano | entre parênteses, logo após os autores, seguido de ponto | [RG] |
| Caixa do título | só a primeira palavra, a primeira depois de ":" e nomes próprios; periódico mantém as maiúsculas | [RG] |
| Artigo | Autor (Ano). Título. *Periódico*, *volume*(número), 10–20. DOI | [RG] 10.1 |
| Livro | Autor (Ano). *Título* (2nd ed.). Editora. DOI ou URL | [RG] 10.2 |
| Capítulo | Autor (Ano). Título. In A. Organizador (Ed.), *Livro* (pp. 10–20). Editora. | [RG] 10.3 |
| Tese | Autor (Ano). *Título* [Doctoral dissertation, Universidade]. Repositório. | [RE] 10.6 |
| Página web | Autor (Ano, mês dia). *Título*. Site. URL | [RE] 10.16 |
| Sem data | (n.d.) | [RE] |
| Local da editora | não entra | [RG] |
| Páginas | meia-risca, sem espaços | [RG] |
| DOI e URL | DOI como https://doi.org/…; sem ponto final | [RG] |
| Data de acesso | só em página que muda: "Retrieved mês dia, ano, from URL" | [RE] 10.16 |

**Não consta nestes dois guias** (as páginas HTML do site não puderam ser lidas):
citações no texto, limite de autores, recuo e espaçamento da lista, desempate da ordem e
como traduzir "&", "In", "Eds.", "n.d." num trabalho em português.

---

## Revistas

Os valores de cada revista vivem em `backend/rulesets/<slug>/vN.yaml`, versionados
e imutáveis depois de semeados. Esta skill é referência de **norma**; a diretriz
de periódico é dado, não código. Revistas da F6: **Caminhos da Geografia** e
**Geousp**.
