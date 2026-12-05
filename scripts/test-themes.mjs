// Teste de navegador dos temas do baralho (docs/temas.md).
//
// Uso (na raiz do repositório, com o servidor no ar servindo o site e o jogo, em localhost:8080):
//   cd server && BINGEDECK_SITE_DIR=../site BINGEDECK_SERVE_SITE=true go run ./cmd/bingedeck serve
//   npm i --no-save playwright && node scripts/test-themes.mjs [http://localhost:8080/]
import { createRequire } from 'node:module';
const { chromium } = createRequire(import.meta.url)('playwright');

const BASE = (process.argv[2] || 'http://localhost:8080/').replace(/\/?$/, '/');
const GUIDE = BASE + 'aneis-de-poder/#lang=en';
let failures = 0;
const check = (ok, msg) => { console.log((ok ? 'ok   ' : 'FAIL ') + msg); if (!ok) failures++; };

const browser = await chromium.launch();
const errors = [];
const watch = p => {
  p.on('pageerror', e => errors.push(e.message));
  p.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
};
const ready = p => p.waitForFunction(() => document.getElementById('data-loading').hidden === true);
const grid = p => p.locator('#trunfo-grid > *').count();
const opt = (p, name) => p.locator(`#theme-grid label:has-text("${name}") input`);

const ctx = await browser.newContext({ viewport: { width: 1100, height: 900 } });
const page = await ctx.newPage();
watch(page);
await page.goto(GUIDE);
await ready(page);
await page.evaluate(() => setView('trunfo'));

console.log('\n# lista de fichas');
check(await grid(page) === 28, 'sem tema: 28 fichas');
await page.click('#theme-summary');
await opt(page, 'Dwarves').check();
check(await grid(page) === 4, 'Anões: 4 fichas');
check(await page.locator('#theme-grid input:disabled').count() === 3, 'grupos que não combinam ficam desabilitados');
await opt(page, 'Elves').check();
check(await grid(page) === 12, 'Anões + Elfos: 12 fichas (Adar entra como elfo pela tag)');
check((await page.textContent('#theme-summary')).includes('12 cards'), 'resumo mostra a contagem');
await page.evaluate(() => setSpoilerLimit('t2'));
check((await page.textContent('#theme-summary')).includes('10 cards'), 'limite T2: só as cartas visíveis são contadas (10)');
await page.evaluate(() => setSpoilerLimit('all'));
await page.keyboard.press('Escape');
check(!(await page.evaluate(() => document.getElementById('theme-box').open)), 'Esc fecha o quadro de temas');
await page.evaluate(() => resetFilters());
check(await grid(page) === 28, '"Limpar filtros" volta às 28 fichas');

console.log('\n# jogo online com tema');
await page.evaluate(() => { state.theme = ['faction:Anões']; renderTrunfo(); openGamePanel(); });
await page.waitForSelector('#game-players');
check(await page.locator('button:has-text("Create room")').isDisabled(), 'só Anões (4 cartas): criar sala desabilitado');
check((await page.locator('.theme-sum.bad').count()) === 1, 'aviso de poucas cartas');
await page.evaluate(() => { state.theme = ['faction:Elfos', 'faction:Anões']; renderTrunfo(); renderGame(); });
await page.fill('#game-name', 'Ana');
await page.click('button:has-text("Create room")');
await page.waitForSelector('.theme-line');
const code = await page.evaluate(() => game.joined.code);
check((await page.locator('.theme-line').innerText()).includes('12 cards'), 'saguão mostra o tema e 12 cartas');

const ctx2 = await browser.newContext({ viewport: { width: 390, height: 800 } });
const p2 = await ctx2.newPage();
watch(p2);
await p2.goto(BASE + 'aneis-de-poder/#lang=en&convite=' + code);
await ready(p2);
await p2.fill('#game-name', 'Bia');
await p2.click('.game-btn.primary:has-text("Join")');
await p2.waitForFunction(() => game.state && game.state.game && game.state.room.phase === 'playing');
check(await p2.evaluate(() => game.state.game.counts.reduce((a, b) => a + b, 0)) === 12, 'a partida distribui só as 12 cartas do tema');
check(await p2.evaluate(() => !!game.state.room.theme.specialDropped), 'sem Sauron no tema: Super Trunfo retirado');
check((await p2.locator('.theme-line').first().innerText()).includes('No Super Trunfo'), 'o convidado vê o tema e o aviso');

console.log('\n# sem tema nada muda');
const ctx3 = await browser.newContext();
const p3 = await ctx3.newPage();
watch(p3);
await p3.goto(GUIDE);
await ready(p3);
await p3.evaluate(() => { setView('trunfo'); openGamePanel(); });
await p3.waitForSelector('#game-players');
check(!(await p3.locator('button:has-text("Create room")').isDisabled()), 'sem tema, criar sala está habilitado');

check(errors.length === 0, 'sem erros no console' + (errors.length ? ': ' + errors.join(' | ') : ''));
await browser.close();
console.log(failures ? `\n${failures} falha(s)` : '\ntudo certo');
process.exit(failures ? 1 : 0);
