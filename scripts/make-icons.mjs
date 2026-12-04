// Gera os PNGs dos ícones do app (site/icons/*.png) a partir dos SVGs da mesma pasta.
// Uso (na raiz do repositório):  npm i --no-save playwright && node scripts/make-icons.mjs
import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');

const dir = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'site', 'icons');
const jobs = [
  ['icon.svg', 'icon-192.png', 192],           // "any": cantos arredondados, fundo transparente fora
  ['icon.svg', 'icon-512.png', 512],
  ['icon-maskable.svg', 'icon-maskable-512.png', 512], // "maskable": fundo cheio, conteúdo na zona segura
  ['icon-full.svg', 'apple-touch-icon.png', 180],      // iOS: fundo cheio, sem transparência (o iOS arredonda)
];

const browser = await chromium.launch();
for (const [svg, png, size] of jobs) {
  const page = await browser.newPage({ viewport: { width: size, height: size } });
  await page.setContent(`<style>html,body{margin:0;background:transparent}svg{display:block;width:${size}px;height:${size}px}</style>${readFileSync(path.join(dir, svg), 'utf8')}`);
  await page.screenshot({ path: path.join(dir, png), omitBackground: true, clip: { x: 0, y: 0, width: size, height: size } });
  await page.close();
  console.log('ok', png);
}
await browser.close();
