// BingeDeck — service worker (PWA). Estratégia e como atualizar: docs/pwa.md.
//
// Resumo:
//   - install: guarda o "casco" do site e os guias listados em guides.json (página +
//     manifest + dados), para abrir offline;
//   - arquivos do próprio site: rede primeiro, cache como reserva. Online, uma mudança
//     no site aparece ao recarregar (o servidor já manda no-cache); offline, vale a cópia;
//   - fontes do Google: cache, com atualização em segundo plano;
//   - NUNCA intercepta: métodos que não sejam GET, o jogo (/v1/…, WebSocket), convites
//     (/j/…), /qr/…, /healthz, /metrics, e tudo que vem de outro endereço (inclusive o
//     Cloudflare Web Analytics). Esses seguem direto para a rede, como antes.
//
// Funciona na raiz (https://bingedeck.tiodati.dev/) e em subcaminho
// (https://aquele-dinho.github.io/bingedeck/): tudo é relativo ao escopo do worker.
'use strict';

// Mude só se a lista de arquivos do casco mudar ou para forçar limpeza geral dos caches.
const VERSION = 'v4';
const SHELL_CACHE = 'bingedeck-site-' + VERSION;
const FONT_CACHE = 'bingedeck-fonts-' + VERSION;

const SCOPE = new URL(self.registration.scope);
const rel = path => new URL(path, SCOPE).href;

const SHELL = [
  './', 'privacidade/', 'guides.json', 'game.json', 'manifest.webmanifest',
  'assets/analytics.js', 'assets/bingedeck-client.js', 'assets/bingedeck-crumbs.js', 'assets/bingedeck-resume.js', 'assets/bingedeck-themes.js', 'assets/pwa.js',
  'icons/icon.svg', 'icons/icon-192.png', 'icons/icon-512.png', 'icons/apple-touch-icon.png',
];
const NEVER = ['v1/', 'j/', 'qr/', 'healthz', 'metrics'];
const FONT_HOSTS = ['fonts.googleapis.com', 'fonts.gstatic.com'];

// Cache.add() com tolerância: um arquivo que falha não impede o resto de ser guardado.
async function put(cache, url) {
  try {
    const res = await fetch(new Request(url, { cache: 'reload' }));
    if (res.ok) await cache.put(url, res);
  } catch (e) { /* offline na instalação: o cache em tempo de execução completa depois */ }
}

async function precacheGuides(cache) {
  try {
    const res = await fetch(new Request(rel('guides.json'), { cache: 'reload' }));
    if (!res.ok) return;
    const catalog = await res.clone().json();
    await cache.put(rel('guides.json'), res);
    for (const g of catalog.guides || []) {
      const dir = new URL(g.path, SCOPE);
      await put(cache, dir.href);
      const mres = await fetch(new Request(new URL(g.manifest, SCOPE), { cache: 'reload' }));
      if (!mres.ok) continue;
      const manifest = await mres.clone().json();
      await cache.put(new URL(g.manifest, SCOPE).href, mres);
      for (const f of Object.values(manifest.files || {})) await put(cache, new URL(f.path, new URL(g.manifest, SCOPE)).href);
    }
  } catch (e) { /* idem */ }
}

self.addEventListener('install', event => {
  event.waitUntil((async () => {
    const cache = await caches.open(SHELL_CACHE);
    await Promise.all(SHELL.map(p => put(cache, rel(p))));
    await precacheGuides(cache);
    await self.skipWaiting();
  })());
});

self.addEventListener('activate', event => {
  event.waitUntil((async () => {
    const keep = new Set([SHELL_CACHE, FONT_CACHE]);
    for (const k of await caches.keys()) if (k.startsWith('bingedeck-') && !keep.has(k)) await caches.delete(k);
    await self.clients.claim();
  })());
});

function inScope(url) {
  return url.origin === SCOPE.origin && url.pathname.startsWith(SCOPE.pathname);
}
function isNever(url) {
  const sub = url.pathname.slice(SCOPE.pathname.length);
  return NEVER.some(p => sub === p || sub.startsWith(p));
}

// Chave de cache sem ?query e sem #fragmento: ?source=pwa, ?server=… e afins não
// criam cópias separadas.
function cacheKey(url) {
  const u = new URL(url);
  u.search = '';
  u.hash = '';
  return u.href;
}

// Rede primeiro. Se a rede demorar mais que NETWORK_TIMEOUT e houver cópia, usa a cópia
// (rede ruim no celular), mas deixa a resposta nova ser guardada para a próxima vez.
const NETWORK_TIMEOUT = 5000;

async function networkFirst(request) {
  const cache = await caches.open(SHELL_CACHE);
  const key = cacheKey(request.url);
  // cache: 'no-cache' = sempre revalida (304 se não mudou), mesmo que o host (GitHub Pages:
  // max-age=600) deixasse o cache HTTP do navegador reaproveitar a cópia por alguns minutos.
  const network = fetch(request, { cache: 'no-cache' }).then(res => {
    if (res.ok && res.type === 'basic' && !res.redirected) cache.put(key, res.clone());
    return res;
  });
  const cached = await cache.match(key);
  if (!cached) return network; // nada guardado: espera a rede (e falha como sempre, se cair)
  const timeout = new Promise(resolve => setTimeout(() => resolve(cached), NETWORK_TIMEOUT));
  // Se a rede falhar (offline), cai na cópia guardada.
  return Promise.race([network.catch(() => cached), timeout]);
}

async function staleWhileRevalidate(request) {
  const cache = await caches.open(FONT_CACHE);
  const hit = await cache.match(request);
  const fresh = fetch(request).then(res => { if (res.ok || res.type === 'opaque') cache.put(request, res.clone()); return res; });
  if (hit) { fresh.catch(() => {}); return hit; }
  return fresh;
}

self.addEventListener('fetch', event => {
  const req = event.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (FONT_HOSTS.includes(url.hostname)) {
    event.respondWith(staleWhileRevalidate(req));
    return;
  }
  if (!inScope(url) || isNever(url)) return; // deixa a rede cuidar
  // Pedidos com Range (vídeo/áudio) ou sem cache possível: direto.
  if (req.headers.has('range')) return;
  event.respondWith(networkFirst(req));
});
