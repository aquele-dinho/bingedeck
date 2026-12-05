# Voltar de onde parou

Quem fecha o app (ou a aba) e abre de novo volta ao ponto em que estava: mesmo guia, mesma visão, mesmos
spoilers e filtros, mais ou menos a mesma rolagem e, se houver partida em andamento, a mesma sala.
Tudo fica no aparelho (`localStorage`); nada vai para o servidor nem para a contagem de visitas.

## O que é guardado

Chave `bingedeck:last` (JSON com `v: 1`), gerida por `site/assets/bingedeck-resume.js`:

```json
{ "v": 1, "guide": "aneis-de-poder", "at": 1764900000000,
  "guides": { "aneis-de-poder": { "at": 1764900000000, "state": {
    "view": "arcs", "spoilerLimit": "t3e3", "seasonFilter": "1", "charFilters": ["galadriel"],
    "searchQuery": "", "trunfoFaction": "all", "trunfoSort": "poder",
    "filtersOpen": true, "scroll": 300, "game": false } } } }
```

- `guide` + `at`: último lugar visitado (`null` = página inicial). Só o app instalado usa, na abertura.
- `guides.<id>.state`: o que cada guia quiser guardar. O formato do estado é do guia; a página
  `site/aneis-de-poder/index.html` valida **cada campo** contra os valores permitidos (`sanitizeResume`).
- A sala do jogo continua nas chaves de antes (`bingedeck:sessions`, 24 h); o estado só guarda se o painel do
  jogo estava aberto (`game`).

## Quando volta

| Situação | Resultado |
|---|---|
| App instalado aberto pelo ícone (`start_url` = `./?source=pwa`, sem `#`), último uso há ≤ 12 h | Abre no último guia (redirecionamento em `site/index.html`, antes de pintar) |
| App instalado, último lugar foi a página inicial, ou passou de 12 h | Abre a página inicial |
| Qualquer abertura de um guia | Aplica o estado salvo (≤ 30 dias) **antes** da primeira pintura: sem piscar visão ou spoilers errados |
| Abriu sem `#` e o painel do jogo estava aberto, com sessão deste guia | Reabre as cartas e volta à sala (`resume`). Sala que acabou: lobby, sem erro, sessão descartada |
| Link de convite (`/j/CODE`, `#convite=`, `#sala=`), `#lang=`, `?server=` | Sempre vence o que estava salvo |
| Link comum para a página inicial (sem `?source=pwa`) | Nunca redireciona; o guia tem o link "← Início" no rodapé |

Precedência: URL > estado salvo > padrões.

## Spoilers

Restaura **exatamente** o limite que a pessoa escolheu. Valor ausente, inválido ou expirado cai no padrão de
sempre (`all`, "T3 completa"). O estado salvo nunca afrouxa um limite escolhido.

## Quando é gravado

Adiado em 400 ms depois de cada mudança (visão, filtros, busca, ordenação, painel de filtros, rolagem,
painel do jogo), e na hora em `visibilitychange` (escondida) e `pagehide`: no celular o sistema pode matar o
app logo depois. Armazenamento indisponível (modo privado, bloqueado) é ignorado: o guia funciona com os padrões.

## Apagar

- "Limpar filtros" no guia limpa fase, personagens, busca e ordenação (o limite de spoilers é uma escolha à
  parte e fica).
- A página de privacidade tem o botão "Esquecer onde parei" (`BingeDeckResume.clear()`).
- Limpar os dados do site no navegador apaga tudo.

## Para um guia novo

1. Inclua `<script src="../assets/bingedeck-resume.js">` antes do script do guia.
2. Escolha um id (`[a-z0-9-]`, igual ao nome da pasta, pois é o que a página inicial usa para abrir
   `<id>/`) e chame `BingeDeckResume.load(id)` ao iniciar e `BingeDeckResume.save(id, estado)` ao mudar.
3. Valide cada campo ao ler; aplique antes da primeira pintura.
4. Ofereça um link de volta à página inicial (`../`).

## Teste

`node scripts/test-resume.mjs` (Playwright, servidor no ar; instruções no cabeçalho do script) cobre:
voltar depois de fechar, limpar filtros, registro corrompido/de outra versão/valores inválidos/expirado,
armazenamento bloqueado, app instalado (abre no último guia, volta à inicial, mais de 12 h, fragmento),
navegador comum, e o jogo (mesma sala, sala inexistente, convite vence).
