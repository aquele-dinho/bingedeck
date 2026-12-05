# Temas: jogar só com parte do baralho

Quem cria a partida pode escolher um **tema** (anões, elfos…) e jogar só com as cartas relacionadas a ele. Vale no jogo online (o anfitrião escolhe e todos jogam o mesmo baralho) e na lista de fichas do guia. Issue #33.

## Como as cartas entram num grupo

Um tema é um conjunto de **grupos**. Há duas fontes de grupo:

- **Facções:** toda facção já é um grupo, com id `faction:<nome da facção>` (ex.: `faction:Anões`). Não precisa declarar nada.
- **Grupos extras:** declarados em `groups[]` do `deck.json`, com rótulo em PT e EN. A carta entra num grupo extra pela lista `tags` dela. Uma tag também pode ser o id de uma facção: no baralho dos Anéis, Adar (facção Sombra & Mordor, mas um elfo corrompido) tem `"tags": ["faction:Elfos"]` e por isso também conta no grupo Elfos.

```json
"groups": [
  { "id": "faction:Elfos", "related": ["faction:Anões", "faction:Númenor & Homens"] },
  { "id": "durin-line", "label": { "pt": "Linhagem de Durin", "en": "Durin's line" }, "related": ["faction:Anões"] }
],
"cards": [ { "id": "tc_adar", "faction": "Sombra & Mordor", "tags": ["faction:Elfos"] } ]
```

- Grupo de facção só precisa de entrada em `groups` se for dizer o `related`; sem rótulo, o nome da facção é o rótulo (o guia traduz as facções pelo próprio dicionário).
- Grupo extra precisa de `label` em todos os idiomas do baralho e de ao menos uma carta com a tag.
- Os `code`s das cartas **não são renumerados** num tema (a letra continua valendo para o Super Trunfo).
- Esquema: `site/schemas/deck.v1.json` (`groups`, `tags`). `bingedeck validate` confere tags sem grupo, grupos sem carta, `related` que não existe e rótulos faltando.

## Combinação: grupos "relacionados"

A escolha pode ter vários grupos (a união das cartas), **mas só grupos que combinam**: `related` lista os grupos que combinam com um grupo, e vale nos dois sentidos (basta um lado declarar). Uma escolha é válida quando **todos os pares** combinam. Isso mantém a partida temática: no baralho dos Anéis, Anões combina com Elfos, mas não com Sombra & Mordor. Quem escolhe um grupo vê os que não combinam desabilitados.

Quais pares combinam é decisão editorial de cada guia (aliados, rivais da mesma história, mesmo lugar). No baralho dos Anéis estão em `site/aneis-de-poder/data/deck.json`.

## Mínimo de cartas

Uma partida com tema precisa de **pelo menos 8 cartas** (`deck.MinThemeCards`, conferido no servidor e espelhado no site). O baralho inteiro continua valendo como antes, sem esse mínimo. Um tema pequeno gera partidas curtas: com 8 cartas e 2 jogadores, a média é de uns 7 rodadas.

## Super Trunfo num tema

A regra do Super Trunfo só vale se a carta dele **e** alguma carta da letra que o vence estão no tema. Se não, a regra é retirada para aquela partida (a partida é comum) e a sala avisa os jogadores. O tema nunca é recusado por isso.

## Online

Veja [protocolo.md](protocolo.md): `create` aceita `filter.groups`; o servidor resolve os ids no baralho que ele mesmo baixou e conferiu (o navegador nunca manda cartas) e devolve `room.theme` em todo `state`. O tema vale para a vida toda da sala, inclusive nas revanches; mudar de tema é criar outra sala. A seleção usa o baralho publicado: versão e hash em `joined.deck` continuam os do baralho inteiro.

## Spoilers

- O seletor só mostra grupos que têm ao menos uma carta visível no limite de spoilers de **quem está lendo**, e conta só as cartas visíveis. Um grupo sem carta visível nem aparece (nada de "oculto"), e sai da escolha se o limite ficar mais estrito.
- Os rótulos dos grupos não podem ser spoiler (nada de nome que entregue uma identidade escondida).
- Online, a partida **ignora o limite de spoilers**, como já fazia: o servidor distribui todas as cartas do tema. O tema não muda isso (decisão do #33). A linha "Tema: … · N cartas" da sala mostra o número real de cartas da partida.

## Reuso em outros guias

Nada disto é específico dos Anéis de Poder: o servidor e o módulo `site/assets/bingedeck-themes.js` leem só `groups`, `tags`, `faction` e `rules`. Um guia novo ganha as facções como grupos sem declarar nada; declare `related` entre elas e, só se precisar, grupos extras (droides, wookiees…). A página do guia liga o módulo assim:

```js
THEMES = BingeDeckThemes.create({ cards, groups, rules });  // dados do deck.json
THEMES.resolve(['faction:Elfos', 'faction:Anões']);          // { ok, groups, cards, specialDropped, enough }
THEMES.render({ selection, prefix, label, visible, text, onToggle });  // lista de checkboxes
client.create(name, players, ['faction:Elfos', 'faction:Anões']);
```

Equilíbrio por tema: `go run ./cmd/bingedeck simulate -site ../site -guide <id> -players 2 -groups "faction:Elfos,faction:Anões"`.

Teste de navegador: `node scripts/test-themes.mjs` (Playwright, servidor no ar; instruções no cabeçalho do script).
