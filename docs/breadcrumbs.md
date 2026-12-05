# Trilha de navegação (breadcrumb)

Toda página de guia mostra, no topo, onde a pessoa está e um jeito de voltar:

`BingeDeck › Os Anéis de Poder › Mapa`

Quem chega direto no guia (link de rede social, espelho do GitHub Pages, convite `/j/{código}`) descobre
assim a página inicial e os outros guias, sem editar o endereço.

## Como funciona

Peça compartilhada: `site/assets/bingedeck-crumbs.js` (sem dependências). O guia só dá um ponto de montagem
e avisa o idioma e a visão atuais.

- **BingeDeck**: link para a página inicial. Os endereços saem do endereço do próprio script
  (`../`), então valem na raiz (`bingedeck.tiodati.dev`) e no espelho em subcaminho (`…github.io/bingedeck/`).
- **Título do guia**: vem de `site/guides.json` (campo `title`, no idioma atual, PT como reserva), pelo `id`
  do guia. Se o catálogo não responder, a trilha mostra só `BingeDeck › visão`.
- **Visão atual**: o último item, texto sem link, com `aria-current="page"`. Acompanha a troca de visão e de idioma.
- **Marcação**: `<nav aria-label="Trilha de navegação | Breadcrumb"><ol>…</ol></nav>` e um
  `<script type="application/ld+json" id="bd-crumbs-ld">` com `BreadcrumbList`, mantido igual ao que aparece.
- **Celular**: uma linha só; o título do guia é cortado com reticências quando falta espaço. Some quando a partida
  ocupa a tela cheia (`html.game-sheet-open`); ali vale a barra própria do jogo.
- **Sair durante a partida**: se o guia registrar `beforeLeave`, o clique na trilha passa por ele. O guia dos Anéis
  pergunta o mesmo que o botão "Sair da partida" e, se a pessoa recusar, fica na página.

## Guia novo

1. No topo do contêiner da página (antes do cabeçalho):
   `<div data-bd-crumbs data-guide="<id do guia em guides.json>"></div>`
2. Antes dos outros scripts: `<script src="../assets/bingedeck-crumbs.js"></script>`
3. Textos curtos da visão em PT e EN (no guia dos Anéis, chaves `crumb.*` em `I18N`) e, a cada troca de
   visão ou de idioma: `BingeDeckCrumbs.set({ lang, view })`.
4. Opcional, se o guia tiver jogo: `BingeDeckCrumbs.beforeLeave(() => …)`, devolvendo `false` para cancelar a saída.
5. O arquivo já está na lista do casco do `sw.js` (offline).
