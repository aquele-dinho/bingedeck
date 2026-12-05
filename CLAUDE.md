# BingeDeck — instruções para o Claude Code

Guias interativos de séries e filmes (linha do tempo, mapa, personagens, Super Trunfo, controle de
spoilers), em PT/EN, com um servidor Go que roda o jogo online. Visão geral: `README.md`.

## Mapa do repositório

- `site/<guia>/` — um guia: `index.html` (UI), `manifest.json`, `data/guide.json`, `data/deck.json`.
- `site/schemas/*.v1.json` — contratos dos formatos (guia, baralho, manifesto, catálogo). **Todo dado novo valida contra eles.**
- `site/guides.json` — catálogo; o servidor e a home leem este arquivo.
- `server/` — Go: motor de regras, salas, WebSocket e o comando `bingedeck`.
- `docs/` — documentação em **português** (regras, protocolo, roadmap, planos de guia).
- `harness/` e `.claude/` — o harness de novos guias (ver abaixo).

## Comandos

```bash
cd server
go test ./...                                               # testes do servidor
go run ./cmd/bingedeck validate -site ../site               # catálogo, manifestos, hashes, baralhos
go run ./cmd/bingedeck manifest ../site/<guia>              # recalcula tamanho e sha256 dos dados
go run ./cmd/bingedeck simulate -site ../site -guide <id> -players 2 -games 5000   # equilíbrio do baralho
go run ./cmd/bingedeck check -site ../site <guia>           # referências, spoilers, direitos, equilíbrio (docs/verificacoes.md)
go run ./cmd/bingedeck scaffold -title-pt … -title-en … <id> # guia novo, já passando nas verificações
node scripts/check-render.mjs <guia>                        # renderização em 4 telas (Playwright)
python3 -m http.server 8765 --directory site                # só o site (o guia carrega dados por fetch)
```

Depois de editar qualquer `data/*.json`, rode `manifest`, `validate` e `check`: o CI recusa hash desatualizado e guia que reprova em `check -strict`.
Tailwind é pré-compilado dentro de `index.html`; comando no README (seção CSS).

## Regras que valem para qualquer mudança

- **Idioma:** textos para o público em PT primeiro, EN em `i18n.en`. Docs em `docs/` em português; issues e PRs em inglês.
- **Direitos:** arte original em SVG; **nada de fotos, cenas, pôsteres ou logos** dos filmes/séries. Textos curtos, com palavras nossas, sem citações longas. Rodapé: projeto de fã, sem vínculo com os estúdios. Nomes de atores entram como informação factual.
- **Fatos:** nada de invenção. Cada fato de um plano ou de um guia tem fonte (uma linha em `sources.md` da execução).
- **Spoilers:** a unidade é definida por guia (temporada/episódio, filme). Nenhum texto revela algo antes do seu ponto de liberação; revelações de identidade ficam só em texto travado.
- **Formato:** o servidor só lê `id`, `code`, `name`, `faction`, `stats` das cartas e `attributes`/`rules` do baralho. O resto é apresentação, livre por guia. Mudar o que o servidor lê é mudança de protocolo, não de guia.
- **Sem dependências novas** no site sem motivo forte (é estático, sem build, servido por Pages e pelo servidor Go).
- **Produção e infra** (Cloudflare, tokens, DNS, servidor de casa) são feitas por pessoas, não por agentes. Peça ao Dinho, com um briefing pronto para o projeto `infra`.
- **Git:** branch própria por tarefa, PR para `main`, nunca push direto em `main`, nunca merge feito por agente.

## Harness de novos guias

Pipeline por agentes para criar o guia de outra série ou filme. Desenho e critérios: issue #30.

- Entrada: `/new-guide <id>` (`.claude/commands/new-guide.md`). Sem argumento, mostra o estado e retoma.
- Papéis: subagentes em `.claude/agents/guide-*.md`. Etapas: skills em `.claude/skills/guide-*/SKILL.md`.
- Estado de cada execução: `harness/runs/<id>/` (brief, plano, decisões, status, relatórios). Arquivos, não conversa, são a memória.
- Contrato e portões humanos: `harness/pipeline.md`. Como usar: `harness/README.md`.
- Quem escreve não audita: os auditores rodam em contexto limpo e só relatam.
- Cada papel só edita os arquivos que são dele (tabela em `harness/pipeline.md`).
