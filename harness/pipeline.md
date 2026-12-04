# Pipeline do harness de guias

Contrato entre as etapas e os agentes. Visão geral e critérios de aceitação: issue #30.
Princípio: **agentes propõem, validadores decidem, pessoas aprovam em poucos portões.**
Os agentes só se comunicam por arquivos na pasta da execução (`harness/runs/<id>/`), nunca por conversa.

## Etapas e dependências

```
brief ──G0──► research ──G1──► core congelado ─┬─► data ──► spoilers ─┐
                                               ├─► map               ├─► i18n ─► publish ─► auditores ──G3──► PR
                                               ├─► deck ─► (G2)      │
                                               └─► art ──────────────┘
```

| Etapa | Papel (subagente) | Skill | Entrada | Saída |
|---|---|---|---|---|
| research | `guide-researcher` | `guide-research` | `brief.md` | `docs/guia-<id>.md`, `sources.md`, `core.json`, `reveals.json`, rascunho do baralho |
| data | `guide-data-author` | `guide-data` | plano, `core.json` | `site/<id>/data/guide.json` (PT + EN) |
| spoilers | `guide-data-author` (+ `guide-spoiler-auditor`) | `guide-spoilers` | `reveals.json` | ponto de liberação em cada texto; `reports/spoilers.json` |
| map | `guide-cartographer` | `guide-map` | plano, `core.json` | coordenadas, regiões, rotas, camada SVG do mapa |
| deck | `guide-deck-designer` | `guide-deck` | rascunho do baralho | `site/<id>/data/deck.json`, `reports/simulate.md` |
| art | `guide-art-director` | `guide-art` | `scene`/`sigil` do baralho | cenas e brasões SVG, `reports/art.md` |
| i18n | `guide-integrator` | `guide-i18n` | tudo acima | PT/EN completos |
| publish | `guide-integrator` | `guide-publish` | tudo acima | catálogo, manifesto, QR, README, PR |
| audit | `guide-spoiler-auditor`, `guide-rights-auditor` | (no próprio papel) | o diff | `reports/spoilers.json`, `reports/rights.json` |

Depois do G1 as etapas data, map, deck e art podem rodar em paralelo, cada uma na sua branch
`claude/guide-<id>-<etapa>` e no seu worktree. Para não haver conflito, cada papel só edita os arquivos
da tabela abaixo; o integrador junta as branches.

## Quem edita o quê

| Papel | Pode editar |
|---|---|
| researcher | `docs/guia-<id>.md`, `docs/<id>/deck.json` (rascunho), `harness/runs/<id>/{sources,core,reveals}*` |
| data-author | `site/<id>/data/guide.json` (menos `x`, `y`, `desc` de locais e `routes`), `decisions.md` |
| cartographer | `locations[].x/y/desc` e `routes` do `guide.json`, camada de mapa do `index.html` |
| deck-designer | `site/<id>/data/deck.json`, `decisions.md` |
| art-director | renderizadores de cena e brasão no `index.html`, `reports/art.md` |
| integrator | `site/guides.json` (só a entrada do guia), `manifest.json`, `qrcodes/<id>.*`, README, `docs/roadmap.md`, `site/sw.js` quando preciso |
| auditores | nada (só devolvem o relatório; o orquestrador grava) |

## Portões humanos

| Portão | A pessoa decide | Quando |
|---|---|---|
| G0 Brief | o guia, o escopo, a unidade de spoiler | antes de começar |
| G1 Escopo e spoilers | as "Perguntas para confirmar" do plano (cada uma com um padrão) e a lista de revelações | depois da pesquisa; congela `core.json` |
| G2 Gosto do baralho (opcional) | as cartas e o Super Trunfo; o equilíbrio vem do `simulate` | depois do baralho |
| G3 Revisão final | abrir a prévia, ler o PR, fazer o merge | depois do publish e das auditorias |

O que sai do repositório (tokens, DNS, Cloudflare, servidor de casa) continua com pessoas; para infra,
o agente deixa um briefing pronto para o projeto `infra`.

## `status.json`

```json
{
  "guide": "dune-filmes",
  "stages": {
    "research": { "state": "passed", "attempts": 1, "branch": "claude/guide-dune-filmes-research", "pr": null, "report": null },
    "data":     { "state": "running", "attempts": 1 }
  },
  "gate": { "id": "G1", "answered": true },
  "updated": "2026-12-04T23:30:00Z"
}
```

Estados: `todo` → `running` → `passed` | `failed` | `needs-human`. `failed` só depois de 2 tentativas de correção.

## Verificações

Hoje: `bingedeck validate`, `manifest`, `simulate` e `go test ./...` (limiares do baralho na skill `guide-deck`),
mais a leitura do validador do navegador (`validateData()`). Previstas na issue #30 e ainda **não implementadas**:
`bingedeck check-guide`, `check-spoilers`, rights lint, render check com Playwright e `bingedeck scaffold`.
As skills dizem o que fazer à mão enquanto elas não existem.

## Regras que todo papel herda
Estão no `CLAUDE.md`: fatos com fonte, palavras próprias, arte original, spoilers só depois do ponto de liberação,
PT primeiro e EN completo, nada de produção, nada de push em `main`.
