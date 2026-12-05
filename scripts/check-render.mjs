// Verificação de renderização de um guia (issue #30): abre o guia em 4 tamanhos de tela e confere
//  - nenhum erro no console nem exceção na página;
//  - os dados carregam (o aviso "Carregando…" some) e validateData() não acusa erro;
//  - sem rolagem horizontal;
//  - e guarda uma captura de tela de cada tamanho.
// Grava o relatório no mesmo formato das verificações do Go (check-render.json).
//
// Uso (na raiz do repositório; Playwright com Chromium instalado):
//   node scripts/check-render.mjs <guia>... [--out DIR] [--base URL] [--site site]
//   --out   pasta das capturas e do relatório (padrão: harness/runs/<guia>/reports/render)
//   --base  endereço de um servidor já no ar (padrão: sobe um servidor estático local sobre --site)
// Sai com código 1 se algum guia reprovar. Ver docs/verificacoes.md.
import { createRequire } from 'node:module';
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');

const args = process.argv.slice(2);
const opt = { out: '', base: '', site: 'site' };
const guides = [];
for (let i = 0; i < args.length; i++) {
  if (args[i].startsWith('--')) opt[args[i].slice(2)] = args[++i];
  else guides.push(args[i]);
}
if (!guides.length) {
  console.error('uso: node scripts/check-render.mjs <guia>... [--out DIR] [--base URL] [--site site]');
  process.exit(2);
}

const VIEWPORTS = [
  { w: 1280, h: 800 },
  { w: 390, h: 844 },
  { w: 375, h: 812 },
  { w: 360, h: 640 },
];
const MIME = { '.html': 'text/html', '.json': 'application/json', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.webmanifest': 'application/manifest+json' };

// Servidor estático mínimo (o guia carrega os dados por fetch, então não abre por file://).
function serve(root) {
  const server = http.createServer((req, res) => {
    const u = new URL(req.url, 'http://x');
    let p = path.join(root, decodeURIComponent(u.pathname));
    if (!p.startsWith(path.resolve(root))) { res.writeHead(403).end(); return; }
    if (fs.existsSync(p) && fs.statSync(p).isDirectory()) p = path.join(p, 'index.html');
    fs.readFile(p, (err, data) => {
      if (err) { res.writeHead(404).end('not found'); return; }
      res.writeHead(200, { 'Content-Type': MIME[path.extname(p)] || 'application/octet-stream' }).end(data);
    });
  });
  return new Promise(resolve => server.listen(0, '127.0.0.1', () => resolve(server)));
}

let local = null;
let base = opt.base;
if (!base) {
  local = await serve(path.resolve(opt.site));
  base = `http://127.0.0.1:${local.address().port}/`;
}
base = base.replace(/\/?$/, '/');

const browser = await chromium.launch();
let failed = 0;

for (const id of guides) {
  const outDir = opt.out || path.join('harness', 'runs', id, 'reports', 'render');
  fs.mkdirSync(outDir, { recursive: true });
  const findings = [];
  const add = (severity, rule, where, message) => findings.push({ rule, severity, where, message });
  const metrics = { viewports: [] };

  for (const vp of VIEWPORTS) {
    const where = `${vp.w}×${vp.h}`;
    const ctx = await browser.newContext({ viewport: { width: vp.w, height: vp.h }, serviceWorkers: 'block' });
    const page = await ctx.newPage();
    const localOrigin = new URL(base).origin;
    const consoleErrors = [];
    page.on('pageerror', e => consoleErrors.push('exceção: ' + e.message));
    page.on('console', m => {
      if (m.type() !== 'error') return;
      const loc = m.location()?.url || '';
      // Fontes e métricas de fora do site falham quando não há rede; não são erro do guia.
      if (loc && !loc.startsWith(localOrigin)) return;
      if (/Failed to load resource/.test(m.text()) && !loc.startsWith(localOrigin)) return;
      consoleErrors.push(m.text());
    });
    await page.route(u => !u.href.startsWith(localOrigin) && !u.href.startsWith('data:'), r => r.abort());
    try {
      await page.goto(`${base}${id}/`, { waitUntil: 'load' });
      await page.waitForFunction(() => {
        const el = document.getElementById('data-loading');
        return !el || el.hidden === true || el.getAttribute('role') === 'alert';
      }, null, { timeout: 15000 });
      await page.waitForTimeout(300);
      const loadFailed = await page.evaluate(() => document.getElementById('data-loading')?.getAttribute('role') === 'alert' && !document.getElementById('data-loading').hidden);
      if (loadFailed) add('error', 'load', where, 'os dados do guia não carregaram (mensagem de erro na tela)');

      const v = await page.evaluate(() => (typeof validateData === 'function' ? validateData() : null));
      if (v === null) add('warn', 'validator', where, 'validateData() não existe nesta página');
      else {
        v.errors.forEach(e => add('error', 'validateData', where, `${e.onde}: ${e.problema}`));
        if (vp.w === 1280) v.warnings.forEach(e => add('warn', 'validateData', where, `${e.onde}: ${e.problema}`));
      }
      const sw = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, iw: window.innerWidth }));
      if (sw.sw > sw.iw + 1) add('error', 'overflow', where, `rolagem horizontal: página com ${sw.sw}px numa tela de ${sw.iw}px`);
      metrics.viewports.push({ viewport: where, scrollWidth: sw.sw });
      consoleErrors.forEach(m => add('error', 'console', where, m));
      await page.screenshot({ path: path.join(outDir, `${id}-${vp.w}x${vp.h}.png`), fullPage: false });
    } catch (e) {
      add('error', 'render', where, e.message.split('\n')[0]);
    }
    await ctx.close();
  }

  const errors = findings.filter(f => f.severity === 'error').length;
  const report = { check: 'check-render', guide: id, ok: errors === 0, errors, warnings: findings.length - errors, findings, metrics };
  fs.writeFileSync(path.join(outDir, 'check-render.json'), JSON.stringify(report, null, 2) + '\n');
  console.log(`${report.ok ? '✓' : '✗'} check-render · ${id} · ${errors} erro(s), ${report.warnings} aviso(s) · capturas em ${outDir}`);
  findings.filter(f => f.severity === 'error').forEach(f => console.log(`  erro  [${f.rule}] ${f.where}: ${f.message}`));
  if (!report.ok) failed++;
}

await browser.close();
local?.close();
process.exit(failed ? 1 : 0);
