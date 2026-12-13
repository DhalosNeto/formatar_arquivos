# Critérios do frontend

Regra do projeto (pedido do dono em 13/12/2026): toda tela do `frontend/` segue
estes critérios. Fontes: reels de
[@mr_leoandrade](https://www.instagram.com/reels/DfnQUyJlvTc/) (acessibilidade)
e [@devai.ana](https://www.instagram.com/reels/Dfu2tbXk_uF/) (movimento e leis
de UX), lidos pelos quadros do vídeo; o áudio não foi conferido.

## Acessibilidade (obrigatório, verificável)

1. Contraste de texto de pelo menos **4,5:1**.
2. Botão é `<button>`, link é `<a>`; nada de `div` clicável.
3. **Foco visível** pelo teclado; nunca `outline: none` sem substituto.
4. Imagem com `alt`; botão só de ícone com nome acessível.
5. Alvo de toque de pelo menos **44 × 44 px**.

## Estados de toda tela

Vazio, carregando, erro e sucesso. A tela feliz é a menor parte.

## Leis de UX

| Lei | Na prática |
|---|---|
| Fitts | ação principal grande e perto do conteúdo |
| Hick | poucas escolhas por vez; busca quando a lista de revistas crescer |
| Miller | informação em blocos (3 passos) |
| Doherty | resposta visível em menos de 400 ms; job longo mostra etapa |
| Postel | aceitar arrastar ou clicar; mensagens dizem como corrigir |
| Jakob | padrões conhecidos: envio, lista, download |
| Área do polegar | no celular, ação principal embaixo |
| Frequência de uso | o mais usado primeiro |

## Movimento (12 princípios de animação)

Squash and stretch, antecipação, staging, pose to pose, follow through, slow
in/slow out, arcos, ação secundária, timing, exagero, desenho sólido e apelo.
Aqui: movimento curto (150 a 300 ms), com aceleração e freio, um foco por vez,
e **desligado com `prefers-reduced-motion`** (acréscimo nosso).
