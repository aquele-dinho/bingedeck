# Verificações de um guia

Conferências automáticas que decidem se um guia está pronto (issue #30, fase A). Quem escreve o guia, pessoa ou agente, roda; quem revisa lê o relatório. **Ferramentas decidem, pessoas aprovam.**

Todas vivem no comando `bingedeck` (`server/cmd/bingedeck`, código em `server/internal/check`), menos a de renderização, que precisa de navegador (`scripts/check-render.mjs`).

## Comandos

```bash
cd server
go run ./cmd/bingedeck check -site ../site <guia>              # tudo: manifesto, referências, spoilers, direitos, equilíbrio
go run ./cmd/bingedeck check -site ../site -all -strict         # todos os guias do catálogo; aviso também reprova (o CI usa)
go run ./cmd/bingedeck check -site ../site -reports ../harness/runs/<guia>/reports <guia>   # grava os relatórios JSON
go run ./cmd/bingedeck check-guide|check-spoilers|check-rights|check-balance ../site/<guia>   # uma de cada vez
go run ./cmd/bingedeck scaffold -title-pt "…" -title-en "…" <id>   # guia novo (ver abaixo)

# na raiz, com Playwright e Chromium (como scripts/test-resume.mjs):
node scripts/check-render.mjs <guia> [--out DIR] [--base URL]
```

- Sai com código 1 se algo reprova. **Erro** sempre reprova; **aviso** só com `-strict`.
- `-skip-balance` pula a simulação (4 s por guia) e `-games`/`-seed` a ajustam.
- Os relatórios JSON têm todos o mesmo formato: `{ check, guide, ok, errors, warnings, findings: [ { rule, severity, where, message } ], metrics }`. `rule` é estável (dá para filtrar), `where` diz o caminho do dado e `message` diz o que corrigir. Um agente corrige olhando só o `findings`.
- Em `harness/runs/<id>/reports/`: `check-manifest.json`, `check-guide.json`, `check-spoilers.json`, `check-rights.json`, `check-balance.json` e `render/check-render.json` (com as capturas de tela). Os relatórios dos auditores (`spoilers.json`, `rights.json`, que são leitura de agente) ficam ao lado e não os substituem.

## O que cada uma confere

| Verificação | Erros (reprovam) | Avisos |
|---|---|---|
| **manifest** | `sha256`/`bytes` de `guide.json` e `deck.json` diferentes do disco; id do manifesto | — |
| **check-guide** | formato, id = nome da pasta, versão; ids únicos e bem formados; eventos → temporada, coluna (`eraCol` da mesma temporada), local, personagens; `order` único e consecutivo (1..N); `nextEvents` existem, sem laço nem ciclo; todo personagem aparece em ao menos um evento; rotas só com personagens e locais que existem; coordenadas dentro do mapa 1100×640; sem texto vazio; **i18n**: `pt` e `en` presentes, toda entrada e todo campo de texto traduzidos, sem tradução órfã; **baralho**: `deck.Parse` (o mesmo do servidor), `hubId` existe no guia, facção existe em `factions`, grupos de código 1..N com as letras A–D, tradução de cada carta; **X-Ray**: toda `src` consta de `docs/<id>-xray-fontes.md`; **página**: `RESUME_ID` e `GAME_GUIDE_ID` do `index.html` são o id do guia (cópia de outro guia é o erro clássico), link `../privacidade/` e `../assets/analytics.js` | `nextEvents` apontando para trás na ordem; local sem evento; personagem sem rota; tradução idêntica ao PT em texto longo; **TODO/TBD/FIXME** ainda no texto (o esqueleto do `scaffold` fica assim até ser preenchido) |
| **check-spoilers** | termo de revelação num texto liberado antes dele (PT e EN, cartas, X-Ray, eventos, personagens, locais); item sem ponto de liberação; unidade inexistente; item do X-Ray que libera **antes da própria carta** | `reveals.json` não existe (nada foi conferido) |
| **check-rights** | arquivo de imagem/vídeo no guia (arte é SVG nosso); nome de arquivo com pôster/logo/still; imagem raster embutida (`data:image/png…`); `<img>`, `url()` ou `art` de endereço fora da lista (`aquele-dinho.github.io`, `bingedeck.tiodati.dev`; fontes do Google são aceitas em `url()`) | `™ ® ©` no texto; trecho entre aspas com 15 palavras ou mais (citação longa) |
| **check-balance** | 2/3/4 jogadores, 5000 partidas, semente 42: média de rodadas fora de 45–90; mais de 5% das partidas no limite de 200 rodadas; carta nº 1 vence mais de 1,5× as rodadas da nº 5; 2 jogadores: um assento vence mais de 53% | menos de 20 cartas: o portão não se aplica e nada é simulado |
| **check-render** (navegador) | em 1280×800, 390×844, 375×812 e 360×640: erro no console ou exceção; dados não carregam; `validateData()` do próprio guia acusa erro; rolagem horizontal | avisos do `validateData()` (só no desktop) |

Limiares do equilíbrio: skill `guide-deck`. Eles estão em `check.DefaultThresholds()`.

O `check-guide` repete em Go as regras do `validateData()` que o navegador roda ao abrir o guia (e acrescenta as que só fazem sentido fora dele). O `check-render` chama o `validateData()` de verdade, então os dois lados se vigiam no guia de regressão. O que ainda **não** existe é um conjunto de fixtures ruins rodado nos dois lados para provar que concordam também nos erros (fica para a fase B, quando o runtime do navegador for decidido).

O guia **Os Anéis de Poder** é a fixture de regressão: passa em tudo, sem avisos, e os testes (`server/internal/check`) o estragam de propósito de vários jeitos para provar que cada regra reprova com mensagem clara.

## Spoilers: `harness/runs/<id>/reveals.json`

O pesquisador escreve o arquivo no G1; a verificação o lê (`bingedeck-reveals/v1`, leitura estrita: campo desconhecido é erro).

```json
{
  "format": "bingedeck-reveals/v1",
  "guide": "aneis-de-poder",
  "units": [ { "id": "0", "label": "Até a T2" }, { "id": "1", "label": "T3 Ep.1" }, … ],
  "release": {
    "events":     { "fields": ["t3Ep"],   "default": "0", "text": { "t3Impact": "8" } },
    "characters": {                       "default": "0", "text": { "latestStatus": "8" } },
    "locations":  {                       "default": "0" },
    "cards":      { "fields": ["minT3Ep"], "default": "0", "text": { "t3Bio": "8" } },
    "xray":       { "fields": ["min", "films"] }
  },
  "terms": [
    { "id": "iluvatar", "terms": { "pt": ["Ilúvatar"], "en": ["Ilúvatar"] }, "release": "6", "note": "de onde vem" }
  ]
}
```

- **`units`** é a régua, em ordem: a posição na lista é o posto da unidade (temporada, episódio, filme). Um item só aparece quando a unidade dele já foi vista.
- **`release`** diz, por coleção, onde ler o ponto de liberação de cada item. `fields` são os campos do item que carregam a unidade (o campo genérico `release` vale sempre); o valor pode ser um id de unidade, um número que é um id (`"t3Ep": 4`) ou uma lista de ids (`"films": [...]`, vale o maior). `default` é a unidade de quem não diz nada; **sem `default`, item sem ponto de liberação é erro**. `text` marca campos de texto que liberam depois do item (o status do fim da temporada, a bio completa).
- **`terms`** são as revelações. Cada uma tem os termos por idioma (apelidos, títulos que entregam, grafias em PT e EN) e a unidade que a libera. A busca ignora maiúsculas e acentos e só acha palavra inteira (`Doom` não casa com `Doomsday`).
- O X-Ray segue o mesmo modelo ([xray.md](xray.md)): o item de uma carta nunca libera antes da carta.
- Guias de unidade linear usam `fields: ["min"]`; guias em que o leitor escolhe o que viu (Star Wars) usam `films`.
- Texto curto que entrega a revelação (nome, epíteto, título de evento) é o erro mais comum; o auditor de spoilers (agente, contexto limpo) ainda lê o que a lista de termos não pega, como insinuações.

No guia dos Anéis de Poder os dois termos de teste foram tirados dos próprios dados (aparecem só em texto liberado no episódio indicado). A lista de revelações de verdade da T3 é decisão do G1 e pode crescer.

## `scaffold`: guia novo

```bash
cd server
go run ./cmd/bingedeck scaffold -title-pt "Duna (filmes)" -title-en "Dune (films)" duna-filmes
go run ./cmd/bingedeck scaffold -only run duna-filmes     # só harness/runs/<id> (no G0, antes do guia existir)
```

Cria `site/<id>/` e `harness/runs/<id>/` e já roda as verificações no resultado:

- `index.html`: cópia do guia de referência (`-from`, padrão `aneis-de-poder`) com o id e o título trocados, com a análise, o link de privacidade e o `RESUME_ID`/`GAME_GUIDE_ID` certos. **Ainda fala de Terra-média**: ele diz quantas linhas faltam adaptar. A decisão de extrair um runtime compartilhado fica para depois do Star Wars (issue #30, fase B).
- `data/guide.json` e `data/deck.json`: esqueleto mínimo (1 evento, 4 personagens, 1 local, 4 cartas, 3 atributos), em PT e EN, todo marcado com TODO. Passa em tudo; `-strict` só passa quando não sobrar TODO.
- `manifest.json` com os hashes certos.
- `harness/runs/<id>/`: `brief.md` (do modelo), `status.json`, `reveals.json` (esqueleto), `decisions.md`, `log.md`, `reports/`. Arquivo que já existe não é tocado.
- Não mexe em `site/guides.json`, no README, no `sw.js` nem no roadmap: isso é do integrador, na hora de publicar.
- Recusa sobrescrever uma pasta de guia que já existe.

O esqueleto usa a facção "Elfos" porque o seletor de facções do `index.html` copiado ainda é o dos Anéis de Poder; o agente de baralho e o de arte trocam as duas coisas juntos.

## No CI

- `pages.yml` (job `validate`): `bingedeck check -all -strict` ao lado do `validate`. Guia com hash velho, spoiler fora do lugar, imagem de terceiros ou baralho desequilibrado não vai ao ar.
- `guides.yml` (pull requests que mexem em `site/`, `server/` ou `harness/`): as mesmas verificações e a de renderização, com as capturas de tela como artefato.

## Como acrescentar uma regra

1. Escreva a regra em `server/internal/check/<verificação>.go` com um `rule` novo.
2. Acrescente o caso em `check_test.go`: estrague o guia dos Anéis de Poder de propósito (`mutate`) e confira que a regra reprova.
3. Rode `go test ./...` e `bingedeck check -all -strict`: o guia de regressão tem que continuar passando. Se discordar, corrija o dado ou a regra, e diga qual no PR.
4. Documente na tabela acima.
