# Detalhes da carta (X-Ray)

Cada carta do Super Trunfo pode ter um botão **i** que abre um modal com mais contexto, no estilo do X-Ray do Prime Video: o papel do personagem na história, quem o interpreta e curiosidades. Issue #29.

É só apresentação. O servidor do jogo não usa o bloco `xray`; ele só o confere em `bingedeck validate` (`server/internal/deck`).

## Formato

No `data/deck.json` do guia, dentro de cada carta:

```json
"xray": {
  "role":  [ { "min": 0, "text": { "pt": "…", "en": "…" } },
             { "min": 8, "text": { "pt": "…", "en": "…" } } ],
  "cast":  [ { "min": 0, "text": { "pt": "…", "en": "…" }, "src": ["wp-nome-do-ator"] } ],
  "facts": [ { "min": 0, "text": { "pt": "…", "en": "…" }, "src": ["wp-rop"] } ]
}
```

- `role` é o papel na história; `cast` fala do ator ou atriz (o nome vem do campo `actor` da carta); `facts` são as curiosidades. Todos são listas e todos são opcionais. Seção sem itens liberados não aparece, e carta sem nenhum item liberado fica sem o botão.
- `text` tem os dois idiomas do baralho (PT e EN). Se faltar o EN, o modal cai para o PT, mas a validação recusa a falta.
- `src` lista chaves de fonte. **`cast` e `facts` exigem fonte**; `role` não. As chaves se resolvem num arquivo de fontes do guia (ex.: `docs/aneis-de-poder-xray-fontes.md`).
- Esquema: `site/schemas/deck.v1.json` (`$defs/xray`).

## Spoilers

Cada item tem o **próprio ponto de liberação**; a regra geral é a do guia ([CLAUDE.md](../CLAUDE.md)): nenhum texto revela algo antes dele, e item além do limite do leitor nem é desenhado (nada de "oculto").

- Guias de unidade linear, como Os Anéis de Poder: `min` é o episódio da T3 (0 = até a T2), a mesma régua de `minT3Ep`. No seletor de spoilers: `T2` → 0, `T3 até Ep. 3` → 3, `T3 até Ep. 6` → 6, `T3 completa` → 8. Um item nunca pode ter `min` menor que o `minT3Ep` da própria carta, senão revelaria que a carta existe.
- Guias em que o leitor escolhe o que já viu (Star Wars, por filme): use `films` (lista de ids de filmes) no lugar de `min`; o item aparece quando todos esses filmes estão no conjunto de vistos. O esquema, a validação do servidor e o modal já aceitam o campo; falta só ligar o filtro do guia (no Anéis de Poder a regra está em `xrayMaxEp()` e `xrayVisibleItems()`, em `index.html`, e é o único ponto a trocar).
- Textos curtos (nome, epíteto) não podem conter revelação antes do ponto de liberação; revelações ficam em itens com `min` alto.

## Conferências

- `bingedeck validate` (Go): ponto de liberação em todo item, texto em todos os idiomas, fonte em `cast` e `facts`, chaves bem formadas.
- Ao carregar o guia, `validateData()` repete a checagem no navegador e acusa `min` abaixo do `minT3Ep` da carta.
- Depois de editar o `deck.json`: `bingedeck manifest ../site/<guia>` e `bingedeck validate`.

## Como o modal se comporta

Botão **i** no cabeçalho da carta (grade, duelo e partida). Abre um diálogo (`role="dialog"`, `aria-modal`), com foco preso, Esc/clique fora/✕ para fechar e foco devolvido à carta. Trocar o idioma ou o limite de spoiler com o modal aberto atualiza o texto. Abrir o modal não escolhe atributo nem passa a vez, e na partida ele só mostra dados da carta que o jogador já está vendo.

Offline: os dados novos vão dentro do `deck.json`, que o service worker já guarda com o guia; não é preciso mexer no `sw.js`.
