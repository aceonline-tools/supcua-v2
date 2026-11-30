// Measure every C4 tight row after scrolling it into view, pairing vi with en.
// PLAYWRIGHT_DIR=<dir> PW_CHROME=<optional Chrome> node ... --base <app URL> --out <JSON>
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';
const root = fileURLToPath(new URL('../../../', import.meta.url));
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const catalog = JSON.parse(fs.readFileSync(path.join(root, 'locale/catalog.json'), 'utf8'));
const opt = name => { const i = process.argv.indexOf(name); return i < 0 ? undefined : process.argv[i + 1]; };
const base = opt('--base') ?? 'http://127.0.0.1:5804/';
const output = opt('--out') ?? path.join(root, 'docs/i18n/evidence/c4/tight-rows.json');
const ids = Object.entries(catalog).filter(([id,e]) => id.startsWith('settings.') && e.tight && /Settings|Version row/.test(e.ctx || ''));
ids.push(['settings.upToDate', catalog['settings.upToDate']]);
const browser = await chromium.launch({ headless: true, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) });
const results = [];
let regressions = 0;
for (const scale of [100, 125, 150]) {
  for (const [kind, height, width] of [['default', scale === 100 ? 921 : scale === 125 ? 777 : 633, 984], ['minimum', 381, 624]]) {
    for (const collapsed of [false, true]) {
      const ctx = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: scale / 100 });
      await ctx.route(/\/src\/main\.ts(\?.*)?$/, async route => {
        const response = await route.fetch();
        const body = (await response.text()).replace(/const store = new AppStore\(client, role\);/, 'const store = window.__store = new AppStore(client, role);');
        await route.fulfill({ response, body });
      });
      const page = await ctx.newPage();
      await page.goto(base); await page.locator('[data-testid=nav-settings]').click();
      if (collapsed) await page.locator('.side-toggle').click();
      await page.evaluate(() => { window.__store.updateCheck = { phase: 'up_to_date', current: 'v1.9.0' }; });
      let en;
      for (const lang of ['en', 'vi']) {
        if (lang === 'vi') await page.locator('select').selectOption(lang);
        const rows = await page.evaluate(async entries => {
          const rows = [];
          for (const [id, text] of entries) {
            const el = [...document.querySelectorAll('strong, button, .upd-status')].find(e => e.textContent.trim() === text);
            if (!el) { rows.push({ id, text, present: false }); continue; }
            el.scrollIntoView({ block: 'center', inline: 'nearest' });
            await new Promise(resolve => requestAnimationFrame(resolve));
            const cs = getComputedStyle(el);
            const parent = el.clientWidth ? el : el.parentElement;
            const pcs = getComputedStyle(parent);
            const available = parent.clientWidth - parseFloat(pcs.paddingLeft) - parseFloat(pcs.paddingRight);
            const rects = [];
            const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
            while (walker.nextNode()) {
              if (!walker.currentNode.textContent.trim()) continue;
              const range = document.createRange(); range.selectNodeContents(walker.currentNode);
              rects.push(...range.getClientRects());
            }
            const tops = [];
            for (const rect of rects) if (!tops.some(top => Math.abs(top - rect.top) < 2)) tops.push(rect.top);
            const textWidth = Math.max(0, ...rects.map(r => r.width));
            rows.push({ id, text, present: true, elementScrollWidth: el.scrollWidth, elementClientWidth: el.clientWidth,
              containerScrollWidth: parent.scrollWidth, containerClientWidth: parent.clientWidth,
              availableWidth: available, textWidth, lineCount: tops.length,
              lineHeight: cs.lineHeight, clippedWidth: parent.scrollWidth > parent.clientWidth + 1 || textWidth > available + 1 });
          }
          return rows;
        }, ids.map(([id, e]) => [id, e[lang].replace('{current}', 'v1.9.0')]));
        if (lang === 'en') en = rows;
        for (const [i, row] of rows.entries()) {
          const baseline = en[i];
          row.classification = !row.present ? 'missing row' : lang === 'en' ? 'English baseline' :
            row.lineCount > baseline.lineCount || (row.clippedWidth && !baseline.clippedWidth) ? 'real vi regression' :
            row.clippedWidth ? 'pre-existing en layout issue' : 'fits without extra wrapping';
          if (lang === 'vi' && (row.classification === 'real vi regression' || !row.present)) regressions++;
        }
        results.push({ scale, kind, width, height, collapsed, lang, rows });
      }
      await ctx.close();
    }
  }
}
fs.writeFileSync(output, JSON.stringify({ ids: ids.map(x => x[0]), regressions, results }, null, 1) + '\n');
await browser.close();
console.log(`${ids.length} compact rows/status measured across ${results.length} viewport/sidebar/language combinations; ${regressions} vi regressions`);
process.exitCode = regressions ? 1 : 0;
