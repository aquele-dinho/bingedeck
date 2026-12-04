# Harness de novos guias

Cria o guia de outra série ou filme com um agente (ou vários), com pouca ajuda humana.
Desenho e critérios de aceitação: [issue #30](https://github.com/aquele-dinho/bingedeck/issues/30).
Contrato das etapas: [`pipeline.md`](pipeline.md).

## Como usar

1. No Claude Code, dentro do repositório: `/new-guide <id>` (por exemplo `/new-guide duna-filmes`).
2. O comando cria `harness/runs/<id>/` a partir de [`brief.template.md`](brief.template.md) e pergunta o que faltar.
3. Os agentes pesquisam e escrevem o plano; o pipeline **para no G1** para você responder às perguntas do plano.
4. Depois do G1 os agentes constroem dados, mapa, baralho e arte, rodam as verificações e abrem um PR.
5. Você revisa e faz o merge (G3). Agentes nunca fazem merge.
6. `/new-guide` sem argumento mostra o estado de cada guia; `/new-guide <id>` retoma de onde parou.

## O que existe

```
CLAUDE.md                       regras do projeto (carregado em toda sessão)
.claude/settings.json           permissões (rodar validate/simulate/test; proibido push em main e merge)
.claude/commands/new-guide.md   o orquestrador
.claude/agents/guide-*.md       os papéis (pesquisa, dados, mapa, baralho, arte, integração, 2 auditores)
.claude/skills/guide-*/SKILL.md as etapas (passo a passo, "pronto quando", erros comuns)
harness/pipeline.md             dependências, quem edita o quê, portões, status.json
harness/brief.template.md       a entrada do pipeline
harness/runs/<id>/              estado de cada execução: brief, plano, fontes, decisões, relatórios, log
```

## Limites desta primeira versão

- As verificações novas da issue #30 (`check-guide`, `check-spoilers`, rights lint, render check, `scaffold`) ainda não existem;
  as skills usam `validate`, `manifest`, `simulate` e conferência visual enquanto isso.
- O `index.html` de cada guia ainda é uma cópia (~218 KB) do guia dos Anéis; a decisão de extrair um runtime compartilhado fica para depois do Star Wars.
- Ainda não foi rodado de ponta a ponta: o piloto (próximo guia do roadmap) vai ajustar os prompts.

## Como evoluir

- **Novo papel:** crie `.claude/agents/guide-<papel>.md` (frontmatter `name`, `description`, `tools`) e a skill da etapa; acrescente a linha em `pipeline.md`.
- **Corrigir um erro recorrente:** ponha a lição na skill da etapa (seção "Mistakes seen before"), não só no PR.
- **Nova verificação:** implemente no comando `bingedeck`, chame na skill e no CI.
