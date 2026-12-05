# App instalável (PWA)

O BingeDeck pode ser instalado no celular (Android, iPhone/iPad) e no desktop (Chrome/Edge): ganha ícone
próprio, abre em tela cheia, sem barra do navegador, e abre **sem internet** (páginas e guias). O jogo
online continua precisando de conexão.

O mesmo código serve os dois endereços, na raiz (`https://bingedeck.tiodati.dev/`) e em subcaminho
(`https://aquele-dinho.github.io/bingedeck/`): **tudo é relativo** (`start_url: "./"`, `scope: "./"`,
ícones e `sw.js` relativos). Nunca use caminhos começando com `/` no manifesto, no service worker ou nas
`<link>` das páginas.

## Peças

| Arquivo | Para quê |
|---|---|
| `site/manifest.webmanifest` | Nome, ícones, cores, `display: standalone`, `start_url`/`scope` relativos |
| `site/icons/` | `icon.svg` (favicon e fonte), PNGs 192/512 (`any`), 512 `maskable`, `apple-touch-icon.png` (180) |
| `site/sw.js` | Service worker, na raiz para o escopo cobrir todos os guias |
| `site/assets/bingedeck-themes.js` | Grupos e temas do baralho: valida a escolha e desenha o seletor (ver `docs/temas.md`) |
| `site/assets/bingedeck-resume.js` | Guarda onde a pessoa estava e abre o último guia ao iniciar o app instalado (ver `docs/retomar.md`) |
| `site/assets/bingedeck-crumbs.js` | Trilha de navegação dos guias (ver `docs/breadcrumbs.md`); fica na lista do casco do `sw.js` |
| `site/assets/pwa.js` | Registra o service worker e guarda o convite de instalação; expõe `window.BingeDeckPWA` |
| `site/index.html` | Botão "Instalar o app" (onde o navegador oferece) e dica "Compartilhar → Adicionar à Tela de Início" no iOS, em PT/EN |
| `server/internal/server/static.go` | Serve `.webmanifest` como `application/manifest+json` (a imagem distroless não tem `/etc/mime.types`) |

Cada página (início, privacidade, guias) liga o manifesto, define `theme-color` (claro/escuro), o ícone e as
meta tags do iOS (`apple-mobile-web-app-*`). **Guia novo:** copie esse bloco do `<head>` do guia existente
e inclua `<script src="../assets/pwa.js" defer>`. Se o guia estiver em `guides.json`, o service worker o
guarda para uso offline sozinho (página + `manifest.json` + arquivos de dados), sem mexer no `sw.js`.

## Estratégia de cache

- **Instalação:** guarda o "casco" (início, privacidade, `guides.json`, `game.json`, scripts, ícones) e,
  para cada guia de `guides.json`, a página, o `manifest.json` e os arquivos de dados.
- **Arquivos do próprio site:** *rede primeiro* (sempre revalidando, `cache: 'no-cache'`), com cache como
  reserva. Online, uma mudança no site aparece ao recarregar, mesmo no GitHub Pages (que manda `max-age=600`).
  Offline, vale a última cópia buscada. Se a rede demorar mais de 5 s e houver cópia, usa a cópia (rede ruim).
- **Fontes do Google:** cache com atualização em segundo plano; offline, a tipografia continua.
- **Nunca intercepta:** métodos que não sejam GET, `v1/…` (jogo/WebSocket), `j/…` (convites), `qr/…`,
  `healthz`, `metrics`, pedidos com `Range` e qualquer pedido para outro endereço (como o Cloudflare Web
  Analytics). Esses vão direto para a rede.
- **Chave de cache** sem `?query` nem `#fragmento`: `?source=pwa`, `?server=…` e `#convite=…` não criam cópias.
- **Offline no jogo online:** o botão abre, mas a conexão falha e a interface mostra "Conexão perdida.
  Reconectando…", como em qualquer queda de rede. Nenhum lobby ou estado de partida é guardado em cache.

## Atualizar

- Mudou conteúdo de arquivos já existentes? Nada a fazer: a rede vem primeiro.
- Mudou a **lista de arquivos do casco** (`SHELL` em `sw.js`) ou quer limpar todos os caches? Troque
  `VERSION` em `sw.js`. O `activate` apaga os caches `bingedeck-*` antigos.
- Guia novo em `guides.json`: quem já instalou o app guarda o guia na primeira vez que o abre com internet.
  Para guardar para todos já na próxima atualização do service worker, troque `VERSION`.

## Ícones

Fonte em `site/icons/*.svg` (arte original: um baralho em leque com o botão de play; nada de franquias).
Para regerar os PNGs depois de editar os SVGs:

```bash
npm i --no-save playwright && node scripts/make-icons.mjs
```

`icon.svg` → 192/512 (cantos arredondados); `icon-maskable.svg` → 512 maskable (conteúdo dentro da zona
segura de 80%); `icon-full.svg` → `apple-touch-icon.png` (fundo cheio, sem transparência: o iOS arredonda).

## Como foi testado

Chromium headless (Playwright) contra o servidor real (raiz) e contra um servidor estático em `/bingedeck/`
(subcaminho): `Page.getAppManifest` e `Page.getInstallabilityErrors` (os mesmos testes do DevTools e do
Lighthouse) sem erros; modo offline recarrega início, privacidade e o guia com dados; `/healthz`, `/j/…`,
`/qr/…` e pedidos cross-origin não passam pelo service worker; criação de sala por WebSocket funciona com o
service worker ativo; arquivo alterado aparece na recarga seguinte; telas de 320 a 430 px sem rolagem horizontal.
No celular de verdade: Android (Chrome) → menu → "Instalar app"; iPhone (Safari) → Compartilhar →
"Adicionar à Tela de Início".
