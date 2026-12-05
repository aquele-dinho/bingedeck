// Teste de navegador do "voltar de onde parei" (docs/retomar.md).
//
// Uso (na raiz do repositório, com o servidor no ar servindo o site e o jogo):
//   cd server && BINGEDECK_SITE_DIR=../site BINGEDECK_SERVE_SITE=true go run ./cmd/bingedeck serve
//   npm i --no-save playwright && node scripts/test-resume.mjs [http://localhost:8080/]
import { createRequire } from 'node:module';
const { chromium } = createRequire(import.meta.url)('playwright');

const BASE = (process.argv[2] || 'http://localhost:8080/').replace(/\/?$/, '/');
const GUIDE = BASE + 'aneis-de-poder/';
let failures = 0;
const check = (ok, msg) => { console.log((ok ? 'ok   ' : 'FAIL ') + msg); if (!ok) failures++; };

const browser = await chromium.launch();

// Cada cenário usa um contexto novo (armazenamento limpo); `init` roda antes de qualquer script da página.
async function scenario(name, fn, init) {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 800 } });
  if (init) await ctx.addInitScript(init);
  const page = await ctx.newPage();
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  console.log('\n# ' + name);
  try { await fn(page, ctx, errors); } catch (e) { check(false, 'exceção: ' + e.message); }
  await ctx.close();
}
const ready = p => p.waitForFunction(() => document.getElementById('data-loading').hidden === true);
const open = async (p, url = GUIDE) => { await p.goto(url); await ready(p); };
const settle = p => p.waitForTimeout(700); // o salvamento é adiado 400 ms
const stateOf = p => p.evaluate(() => ({
  view: state.view, spoilerLimit: state.spoilerLimit, seasonFilter: state.seasonFilter, charFilters: state.charFilters,
  search: state.searchQuery, faction: state.trunfoFaction, sort: state.trunfoSort,
  select: document.getElementById('spoiler-limit').value, input: document.getElementById('search-input').value,
}));

await scenario('guia: estado volta depois de fechar e abrir', async (p, ctx, errors) => {
  await open(p);
  await p.evaluate(() => {
    setSpoilerLimit('t3e3'); document.getElementById('spoiler-limit').value = 't3e3';
    setSeasonFilter('1'); setSearchQuery('Galadriel'); setTrunfoSort('poder'); setTrunfoFaction('all'); setView('arcs');
    toggleFiltersPanel(true);
  });
  await p.evaluate(() => window.scrollTo(0, 300));
  await settle(p);
  await p.close();
  const p2 = await ctx.newPage(); // "fechar e abrir de novo": página nova, mesmo armazenamento
  p2.on('pageerror', e => errors.push(e.message));
  await open(p2);
  const s = await stateOf(p2);
  check(s.view === 'arcs', 'visão restaurada (arcs)');
  check(s.spoilerLimit === 't3e3' && s.select === 't3e3', 'limite de spoilers restaurado, no estado e no controle');
  check(s.seasonFilter === '1', 'fase restaurada');
  check(s.search === 'Galadriel' && s.input === 'Galadriel', 'busca restaurada');
  check(s.sort === 'poder', 'ordenação das cartas restaurada');
  check(await p2.evaluate(() => document.getElementById('filters-panel').classList.contains('open')), 'painel de filtros aberto');
  check(await p2.evaluate(() => document.getElementById('view-arcs').classList.contains('hidden') === false), 'seção arcs visível');
  const summary = await p2.evaluate(() => document.getElementById('filters-summary').textContent);
  check(/3/.test(summary) && /Galadriel/.test(summary), 'resumo dos filtros mostra limite e busca: ' + summary);
  await p2.waitForTimeout(300);
  check(Math.abs(await p2.evaluate(() => window.scrollY) - 300) < 60 || await p2.evaluate(() => document.documentElement.scrollHeight <= innerHeight + 300), 'rolagem restaurada (ou página curta demais)');
  check(errors.length === 0, 'sem erros no console: ' + errors.join(' | '));
});

await scenario('guia: limpar filtros apaga busca/fase salvas e mantém spoilers', async (p) => {
  await open(p);
  await p.evaluate(() => { setSpoilerLimit('t2'); setSearchQuery('Elrond'); resetFilters(); });
  await settle(p);
  await p.reload(); await ready(p);
  const s = await stateOf(p);
  check(s.search === '' && s.seasonFilter === 'all', 'busca e fase limpas');
  check(s.spoilerLimit === 't2', 'limite de spoilers continua o que a pessoa escolheu');
});

await scenario('registro corrompido, de outra versão ou com valores inválidos é ignorado', async (p, ctx, errors) => {
  const bad = [
    '{not json',
    JSON.stringify({ v: 99, guide: 'aneis-de-poder', at: Date.now(), guides: {} }),
    JSON.stringify({ v: 1, guide: 'aneis-de-poder', at: Date.now(), guides: { 'aneis-de-poder': { at: Date.now(),
      state: { view: '<img src=x>', spoilerLimit: 'tudo', seasonFilter: 9, charFilters: ['nope', 1, {}], searchQuery: 5, trunfoSort: '__proto__', scroll: -4, game: 'sim' } } } }),
    JSON.stringify({ v: 1, guide: 'aneis-de-poder', at: 1, guides: { 'aneis-de-poder': { at: 1, state: { spoilerLimit: 't2', view: 'map' } } } }), // expirado
  ];
  for (const raw of bad) {
    await p.goto(BASE + 'privacidade/');
    await p.evaluate(r => localStorage.setItem('bingedeck:last', r), raw);
    await open(p);
    const s = await stateOf(p);
    check(s.view === 'network' && s.spoilerLimit === 'all' && s.search === '' && s.charFilters.length === 0, 'padrões intactos para ' + raw.slice(0, 40));
  }
  check(errors.length === 0, 'sem erros no console: ' + errors.join(' | '));
});

await scenario('armazenamento bloqueado: tudo funciona com os padrões', async (p, ctx, errors) => {
  await open(p);
  await p.evaluate(() => { setView('map'); setSpoilerLimit('t2'); });
  await settle(p);
  check((await stateOf(p)).view === 'map', 'guia segue funcionando');
  check(errors.filter(e => /localStorage|Storage|denied|SecurityError/i.test(e)).length === 0, 'sem erro de armazenamento: ' + errors.join(' | '));
}, () => {
  const deny = () => { throw new DOMException('blocked', 'SecurityError'); };
  Object.defineProperty(window, 'localStorage', { get: deny, configurable: true });
});

const standalone = () => {
  const mm = window.matchMedia.bind(window);
  window.matchMedia = q => /display-mode:\s*standalone/.test(q) ? { matches: true, media: q, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} } : mm(q);
};
await scenario('app instalado: abre no último guia e a página inicial continua acessível', async (p, ctx) => {
  await open(p);
  await p.evaluate(() => setView('map'));
  await settle(p);
  await p.goto(BASE + '?source=pwa');
  await p.waitForURL(/aneis-de-poder\/$/);
  await ready(p);
  check((await stateOf(p)).view === 'map', 'início do app foi para o último guia, na última visão');
  await p.click('#home-link');
  await p.waitForURL(u => u.pathname === new URL(BASE).pathname);
  check(!/aneis-de-poder/.test(p.url()), 'link "Início" leva à página inicial sem redirecionar de volta');
  await p.goto(BASE + '?source=pwa');
  await p.waitForTimeout(500);
  check(!/aneis-de-poder/.test(p.url()), 'fechado na página inicial: o app reabre nela');
  await p.goto(BASE + '#lang=en');
  check(!/aneis-de-poder/.test(p.url()), 'link com fragmento nunca redireciona');
}, standalone);

await scenario('navegador comum: ?source=pwa não redireciona', async (p) => {
  await open(p);
  await settle(p);
  await p.goto(BASE + '?source=pwa');
  await p.waitForTimeout(500);
  check(!/aneis-de-poder/.test(p.url()), 'fora do app instalado a página inicial abre normalmente');
});

await scenario('app instalado: registro de mais de 12 h não redireciona', async (p) => {
  await p.goto(BASE + 'privacidade/');
  await p.evaluate(() => localStorage.setItem('bingedeck:last', JSON.stringify({ v: 1, guide: 'aneis-de-poder', at: Date.now() - 13 * 3600e3, guides: {} })));
  await p.goto(BASE + '?source=pwa');
  await p.waitForTimeout(500);
  check(!/aneis-de-poder/.test(p.url()), 'abre a página inicial');
}, standalone);

await scenario('jogo: reabrir sem fragmento volta à mesma sala; sala inexistente é descartada em silêncio', async (p, ctx, errors) => {
  await open(p);
  await p.evaluate(async () => { openGamePanel(); const c = await ensureClient(); c.create('Ana', 2); });
  await p.waitForFunction(() => game.joined && game.joined.room);
  const room = await p.evaluate(() => game.joined.room);
  await settle(p);
  await p.close();

  const p2 = await ctx.newPage();
  await open(p2); // sem #convite nem #sala, como o app instalado
  await p2.waitForFunction(() => game.joined && game.joined.room, null, { timeout: 8000 });
  check(await p2.evaluate(() => game.joined.room) === room, 'voltou à mesma sala');
  check(await p2.evaluate(() => state.view) === 'trunfo' && await p2.evaluate(() => game.open), 'painel do jogo aberto na visão das cartas');
  await settle(p2);
  await p2.close();

  const p3 = await ctx.newPage();
  await p3.goto(BASE + 'privacidade/');
  await p3.evaluate(() => { const a = JSON.parse(localStorage.getItem('bingedeck:sessions')); for (const k in a) { a[k].room = 'zzzzzzzzzz'; } localStorage.setItem('bingedeck:sessions', JSON.stringify(Object.fromEntries(Object.values(a).map(s => [s.room, s])))); });
  await open(p3);
  await p3.waitForTimeout(1500);
  check(await p3.evaluate(() => !game.joined && !game.error), 'sala que não existe mais: lobby, sem erro na tela');
  check(await p3.evaluate(() => Object.keys(JSON.parse(localStorage.getItem('bingedeck:sessions') || '{}')).length === 0), 'sessão descartada');
  await p3.reload(); await ready(p3); await p3.waitForTimeout(800);
  check(await p3.evaluate(() => !game.client), 'próxima abertura não tenta de novo');

  const p4 = await ctx.newPage(); // convite no link sempre vence o que estava salvo
  await open(p4, GUIDE + '#convite=K7P3XQ9M');
  check(await p4.evaluate(() => game.invite && game.invite.code === 'K7P3XQ9M'), 'convite no link vence o estado salvo');
  check(errors.filter(e => !/WebSocket|not_found|404/.test(e)).length === 0, 'sem erros de script: ' + errors.join(' | '));
});

await browser.close();
console.log(failures ? `\n${failures} verificação(ões) falharam` : '\ntudo certo');
process.exit(failures ? 1 : 0);
