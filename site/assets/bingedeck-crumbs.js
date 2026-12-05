// BingeDeck — trilha de navegação (breadcrumb) das páginas de guia. Detalhes: docs/breadcrumbs.md.
//
//   BingeDeck › Os Anéis de Poder › Mapa
//
//   - "BingeDeck" volta para a página inicial; o título do guia vem de guides.json (no idioma atual);
//   - o último item é a visão atual: texto, sem link, com aria-current="page";
//   - os endereços são calculados a partir do endereço deste arquivo, então funcionam na raiz
//     (https://bingedeck.tiodati.dev/) e no espelho em subcaminho (…github.io/bingedeck/);
//   - gera também o JSON-LD BreadcrumbList e o mantém igual ao que está na tela.
//
// Uso num guia novo: um ponto de montagem no topo da página e este script.
//
//   <div data-bd-crumbs data-guide="<id do guia em guides.json>"></div>
//   <script src="../assets/bingedeck-crumbs.js"></script>
//
//   BingeDeckCrumbs.set({ lang: 'pt', view: 'Mapa' });    // a cada troca de idioma ou de visão
//   BingeDeckCrumbs.beforeLeave(() => true);              // opcional: devolva false para cancelar a saída
(function () {
  'use strict';

  const script = document.currentScript;
  const root = new URL('../', script ? script.src : location.href); // raiz do site
  const ARIA = { pt: 'Trilha de navegação', en: 'Breadcrumb' };

  const state = { lang: (document.documentElement.lang || 'pt').toLowerCase().startsWith('en') ? 'en' : 'pt', view: '' };
  let mount = null;
  let guide = null;        // entrada do guia em guides.json
  let ready = false;       // o catálogo já respondeu (ou falhou): só então desenha, sem o texto "pular"
  let leaveHook = null;

  function injectStyle() {
    const s = document.createElement('style');
    s.textContent = `
      [data-bd-crumbs] { min-height: 24px; font-size: .75rem; line-height: 1rem; }
      html.game-sheet-open [data-bd-crumbs] { display: none; }
      .bd-crumbs ol { display: flex; flex-wrap: nowrap; align-items: center; margin: 0; padding: 0; list-style: none;
        color: var(--muted-foreground, #9aa7c0); }
      .bd-crumbs li { display: flex; align-items: center; flex: none; min-width: 0; }
      .bd-crumbs li + li::before { content: "›"; content: "›" / ""; padding: 0 6px; opacity: .7; }
      .bd-crumbs li.bd-mid { flex: 0 1 auto; }
      .bd-crumbs li.bd-mid > a { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .bd-crumbs a { display: inline-block; padding: 4px 2px; max-width: 100%; color: inherit; text-decoration: none; border-radius: 4px; }
      .bd-crumbs a:hover { color: var(--foreground, #eef2ff); text-decoration: underline; }
      .bd-crumbs a:focus-visible { outline: 2px solid var(--primary, currentColor); outline-offset: 1px; }
      .bd-crumbs [aria-current="page"] { padding: 4px 2px; white-space: nowrap; color: var(--foreground, #eef2ff); font-weight: 600; }`;
    document.head.appendChild(s);
  }

  function text(map) { return (map && (map[state.lang] || map.pt)) || ''; }

  function link(href, label) {
    const a = document.createElement('a');
    a.href = href;
    a.textContent = label;
    a.addEventListener('click', e => {
      if (e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      if (leaveHook && leaveHook() === false) e.preventDefault();
    });
    return a;
  }

  function structuredData(items) {
    let el = document.getElementById('bd-crumbs-ld');
    if (!el) {
      el = document.createElement('script');
      el.type = 'application/ld+json';
      el.id = 'bd-crumbs-ld';
      document.head.appendChild(el);
    }
    el.textContent = JSON.stringify({
      '@context': 'https://schema.org',
      '@type': 'BreadcrumbList',
      itemListElement: items.map((it, i) => Object.assign(
        { '@type': 'ListItem', position: i + 1, name: it.name }, it.url ? { item: it.url } : {})),
    });
  }

  function render() {
    if (!mount || !ready) return;
    const title = guide ? text(guide.title) : '';
    const guideUrl = guide ? new URL(guide.path, root).href : '';
    const nav = document.createElement('nav');
    nav.className = 'bd-crumbs';
    nav.setAttribute('aria-label', ARIA[state.lang]);
    const ol = document.createElement('ol');
    const items = [{ name: 'BingeDeck', url: root.href }];

    const add = (node, cls) => { const li = document.createElement('li'); if (cls) li.className = cls; li.appendChild(node); ol.appendChild(li); };
    add(link(root.href, 'BingeDeck'));
    if (title) { add(link(guideUrl, title), 'bd-mid'); items.push({ name: title, url: guideUrl }); }
    if (state.view) {
      const cur = document.createElement('span');
      cur.setAttribute('aria-current', 'page');
      cur.textContent = state.view;
      add(cur);
      items.push({ name: state.view });
    }
    nav.appendChild(ol);
    mount.replaceChildren(nav);
    structuredData(items);
  }

  function start() {
    mount = document.querySelector('[data-bd-crumbs]');
    if (!mount) return;
    injectStyle();
    const id = mount.dataset.guide;
    fetch(new URL('guides.json', root).href)
      .then(r => (r.ok ? r.json() : Promise.reject(new Error('guides.json ' + r.status))))
      .then(cat => { guide = (cat.guides || []).find(g => g.id === id) || null; })
      .catch(() => { /* sem catálogo: a trilha mostra só BingeDeck › visão */ })
      .then(() => { ready = true; render(); });
  }

  window.BingeDeckCrumbs = {
    set(next) {
      if (next && next.lang && ARIA[next.lang]) state.lang = next.lang;
      if (next && typeof next.view === 'string') state.view = next.view;
      render();
    },
    beforeLeave(fn) { leaveHook = typeof fn === 'function' ? fn : null; },
  };

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start);
  else start();
})();
