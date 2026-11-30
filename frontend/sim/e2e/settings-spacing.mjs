// PLAYWRIGHT_DIR=/path/with/playwright node sim/e2e/settings-spacing.mjs before|after
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { spawn } from 'node:child_process';
const frontend = fileURLToPath(new URL('../../', import.meta.url));
const phase = process.argv[2];
if (!['before', 'after'].includes(phase)) throw new Error('Expected before or after');
const out = path.join(frontend, 'sim/e2e/evidence/settings-spacing', phase);
fs.mkdirSync(out, { recursive: true });
// Do not reuse auxiliary screenshots from an interrupted candidate.
if (!process.argv.includes('--capture-only')) {
 fs.rmSync(path.join(out, 'layout'), { recursive: true, force: true });
 fs.rmSync(path.join(out, 'layout-last'), { recursive: true, force: true });
}
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const { createServer } = await import(createRequire(path.join(frontend, 'package.json')).resolve('vite'));
const server = await createServer({ root: frontend, logLevel: 'error', server: { host: '127.0.0.1', port: 5816, strictPort: true, fs: { allow: [path.resolve(frontend, '..')] } } });
await server.listen();
const base = 'http://127.0.0.1:5816';
const browser = await chromium.launch({ headless: true, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) });
const measurements = [];
try {
for (const [scale, height] of [[100, 921], [125, 777], [150, 633]]) {
 for (const collapsed of [false, true]) {
  const ctx = await browser.newContext({ viewport: { width: 984, height }, deviceScaleFactor: scale / 100 });
  await ctx.route(/\/src\/main\.ts(\?.*)?$/, async route => {
   const response = await route.fetch();
   await route.fulfill({ response, body: (await response.text()).replace(/const store = new AppStore\(client, role\);/, 'const store = window.__store = new AppStore(client, role);') });
  });
  const page = await ctx.newPage();
  await page.goto(base);
  await page.waitForFunction(() => window.__store?.loaded);
  await page.locator('#boot').waitFor({ state: 'detached' });
  await page.locator('[data-testid=nav-settings]').click();
  if (collapsed) await page.locator('.side-toggle').click();
  for (const lang of ['en', 'vi']) {
   await page.evaluate(async lang => { (await import('/src/i18n/index.ts')).i18n.set(lang); }, lang);
   await page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
   const metrics = await page.evaluate(() => {
    const main = document.querySelector('main');
    const cards = [...document.querySelectorAll('.settings-card')];
    const bounds = cards.map(e => e.getBoundingClientRect());
    const titles = cards.map(e => {
     const title = e.querySelector('h2'), icon = title.querySelector('svg');
     const b = title.getBoundingClientRect(), i = icon?.getBoundingClientRect(), text = (title.querySelector('span') ?? title).getBoundingClientRect();
     return { text: title.textContent, height: b.height, icon: icon?.dataset.icon ?? null, iconSize: i ? [i.width, i.height] : null, centreOffset: i ? (i.top + i.height / 2) - (b.top + b.height / 2) : null, textCentreOffset: i ? (i.top + i.height / 2) - (text.top + text.height / 2) : null, measuredTextGap: i ? text.left - i.right : null, ariaHidden: icon?.getAttribute('aria-hidden'), gap: getComputedStyle(title).gap };
    });
    return { viewport: [innerWidth, innerHeight], mainClientHeight: main.clientHeight, mainScrollHeight: main.scrollHeight, scrolls: main.scrollHeight > main.clientHeight + 1,
     pageScrolls: document.scrollingElement.scrollHeight > innerHeight + 1,
     gaps: bounds.slice(1).map((b,i) => b.top - bounds[i].bottom), cardHeights: bounds.map(b => b.height), titles,
     rows: [...document.querySelectorAll('.setting-row')].map(e => ({ height: e.getBoundingClientRect().height, padding: getComputedStyle(e).padding })) };
   });
   measurements.push({ scale, collapsed, lang, ...metrics });
   if (!collapsed || scale === 100) {
    await page.screenshot({ path: path.join(out, `${lang}-${scale}-${collapsed ? 'collapsed' : 'expanded'}.png`), fullPage: true });
    await page.locator('main').evaluate(e => { e.scrollTop = e.scrollHeight; });
    await page.screenshot({ path: path.join(out, `${lang}-${scale}-${collapsed ? 'collapsed' : 'expanded'}-bottom.png`), fullPage: true });
    await page.locator('main').evaluate(e => { e.scrollTop = 0; });
   }
  }
  await ctx.close();
 }
}
fs.writeFileSync(path.join(out, 'measurements.json'), JSON.stringify({ environment: { node: process.version, browser: browser.version(), platform: process.platform }, measurements }, null, 2) + '\n');
await browser.close();
const run = args => new Promise(resolve => { const child = spawn(process.execPath, args, { cwd: frontend, stdio: ['ignore', 'pipe', 'pipe'] }); let log = ''; child.stdout.on('data', d => { log += d; process.stdout.write(d); }); child.stderr.on('data', d => { log += d; process.stderr.write(d); }); child.on('close', code => resolve({ code, log })); });
for (const [name, args] of (process.argv.includes('--capture-only') ? [] : [
 ['tight-rows', ['sim/e2e/i18n-settings-tight.mjs', '--base', base, '--out', path.join(out, 'tight-rows.json')]],
 ['layout', ['sim/e2e/i18n-layout.mjs', '--settings', '--base', base, '--out', path.join(out, 'layout')]],
])) {
 const result = await run(args);
 fs.writeFileSync(path.join(out, `${name}.log`), result.log);
 console.log(`${name} exit ${result.code}`);
}
} finally { await browser.close(); await server.close(); }
