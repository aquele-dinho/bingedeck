# BingeDeck

Guias interativos de séries — linhas do tempo, mapas, personagens e cartas, com controle de spoilers. PT/EN.
Super Trunfo jogável online (2 a 4 jogadores), com servidor próprio que conhece as regras:
cada jogador só vê a própria carta, sem conta e sem nada guardado depois da partida.

Site: https://bingedeck.tiodati.dev/ — servido da máquina de casa pelo Cloudflare Tunnel, junto com o jogo.
Espelho estático: https://aquele-dinho.github.io/bingedeck/ (GitHub Pages; joga com o mesmo servidor).

## Estrutura

```
site/                      publicado no GitHub Pages (por Actions)
  index.html               página inicial (lê guides.json)
  guides.json              catálogo de guias — lido também pelo servidor do jogo
  game.json                endereço do servidor do jogo (wss://…)
  assets/bingedeck-client.js  cliente do jogo online (conexão, reconexão, sessão)
  assets/analytics.js      contagem de visitas sem cookies (Cloudflare Web Analytics)
  assets/pwa.js            registra o service worker e o botão "Instalar o app"
  manifest.webmanifest, sw.js, icons/   app instalável e uso offline (docs/pwa.md)
  privacidade/             nota de privacidade (PT/EN)
  schemas/                 JSON Schema de cada formato (catálogo, manifesto, guia, baralho)
  <guia>/
    index.html             interface do guia (sem dados)
    manifest.json          versão do guia + tamanho e sha256 de cada arquivo de dados
    data/guide.json        temporadas, eras, personagens, locais, eventos, rotas (+ traduções)
    data/deck.json         baralho do Super Trunfo (+ traduções)
server/                    Go: site, motor de regras, salas, WebSocket, convites curtos, comando bingedeck
  Dockerfile               imagem distroless (~9 MB), sem root
  compose.yml              produção em casa: site + jogo, atrás do proxy de ~/Projects/infra (Cloudflare Tunnel)
  compose.dev.yml          desenvolvimento: site + jogo em http://localhost:8080
docs/regras.md             regras do Super Trunfo implementadas pelo motor
docs/protocolo.md          protocolo do jogo online (WebSocket, mensagens, erros)
docs/analytics.md          analytics do site: decisão, o que mede, como ligar
docs/xray.md               detalhes da carta (X-Ray): formato do bloco `xray`, spoilers por item, fontes
docs/pwa.md                app instalável (PWA): manifesto, service worker, cache offline, ícones
docs/observabilidade.md    métricas (/metrics, Prometheus) e revisão dos logs do servidor
docs/roadmap.md            próximos guias possíveis, em ordem de prioridade
qrcodes/                   QR codes da página inicial e do guia
CLAUDE.md, .claude/        instruções e harness de agentes para criar novos guias (harness/README.md)
harness/                   pipeline, brief e estado das execuções de novos guias
```

## Guias

| Guia | Pasta | Jogável |
|---|---|---|
| Os Anéis de Poder (T1–T3) | [`site/aneis-de-poder/`](site/aneis-de-poder/) | sim |

## Servidor do jogo

```bash
cd server
docker compose up -d --build        # produção: https://bingedeck.tiodati.dev (rede "proxy" do infra)
docker compose -f compose.dev.yml up --build   # desenvolvimento: http://localhost:8080
```

O container serve a pasta `site/` do repositório (somente leitura) e lê os baralhos dela:
uma mudança nos arquivos aparece no site ao recarregar, sem reiniciar nada. Para o espelho no
GitHub Pages, basta o `git push`.

Configuração por variáveis `BINGEDECK_*` (lista em `server/cmd/bingedeck/serve.go`). A mesma
imagem roda em qualquer lugar; para mudar de hospedagem, troque o endereço em `site/game.json`.

Convites: cada sala tem um código curto (`K7P3-XQ9M`), com link `https://bingedeck.tiodati.dev/j/K7P3XQ9M`
e QR code no saguão. QR codes avulsos: `go run ./cmd/bingedeck qr URL arquivo.svg`.

## Rodar localmente

O guia carrega os dados por `fetch`, então precisa de um servidor (abrir o arquivo direto não funciona).
O jeito mais completo é o `compose.dev.yml` acima (site + jogo em http://localhost:8080). Só o site:

```bash
python3 -m http.server 8765 --directory site
```

## Editar dados ou adicionar um guia

1. Edite `site/<guia>/data/*.json` (ou crie a pasta de um guia novo seguindo os schemas).
2. Atualize os hashes do manifesto e valide tudo:

   ```bash
   cd server
   go run ./cmd/bingedeck manifest ../site/<guia>
   go run ./cmd/bingedeck validate -site ../site
   ```

3. Para um guia novo, acrescente a entrada em `site/guides.json` (`"playable": true` se tiver baralho),
   inclua `<script src="../assets/analytics.js" defer></script>` e um link para `../privacidade/`.
4. `git push` — o GitHub Actions valida e publica. O servidor do jogo passa a aceitar o guia sem ser reiniciado.

Para checar o equilíbrio de um baralho, jogue milhares de partidas simuladas:

```bash
go run ./cmd/bingedeck simulate -site ../site -guide aneis-de-poder -players 2 -games 5000
```

## CSS (Tailwind)

Os guias usam Tailwind pré-compilado, embutido em `<style id="tailwind">`.
Ao usar uma classe nova, gere o CSS de novo e cole o resultado nesse bloco:

```bash
npx tailwindcss@3.4.17 --content site/<guia>/index.html -o tailwind.min.css --minify
```

## Validação

- **No push:** `bingedeck validate` confere catálogo, manifestos, hashes e baralhos, e `bingedeck check -all -strict` as referências, os spoilers, os direitos e o equilíbrio (GitHub Actions; [docs/verificacoes.md](docs/verificacoes.md)).
- **No navegador:** cada guia valida as referências dos próprios dados ao carregar; erros aparecem num aviso vermelho no topo.

---

Projeto de fã, sem vínculo com os estúdios.
