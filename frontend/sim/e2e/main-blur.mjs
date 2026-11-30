// PLAYWRIGHT_DIR=<installation> node sim/e2e/main-blur.mjs <sim URL> <evidence dir>
import { languageHarness } from './editor-i18n.mjs';
import { createRequire } from 'node:module';
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium, expect } = require('playwright/test');
const [base = 'http://127.0.0.1:5920', out = 'sim/e2e/evidence/main-blur'] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await chromium.launch({ channel: 'chrome', headless: true });
const results = [];
try {
 for (const lang of ['en', 'vi']) for (const scale of [100, 125, 150]) {
  const page = await browser.newPage({ viewport: { width: 1920, height: 1200 }, reducedMotion: 'reduce' });
  const errors = [];
  page.on('pageerror', e => errors.push(String(e)));
  const harness = languageHarness(lang);
  await harness.expose(page);
  await page.goto(`${base}/?s=${scale}`);
  await harness.initialize(page);
  const main = page.frameLocator('iframe[data-role=main]');
  const ed = page.frameLocator('iframe[data-role=editor]');
  const frame = page.frames().find(f => f.url().includes('sim=1') && !f.url().includes('window=editor'));
  assert.ok(frame, 'main frame');
  await main.getByText('Defense buff', { exact: true }).click();
  const measure = () => frame.evaluate(() => {
   const rect = e => { const r=e.getBoundingClientRect();return [r.x,r.y,r.width,r.height]; };
   return {
    rects: [...document.querySelectorAll('.app,.shell,.sidebar,main,.toolbar,.script-row,main button')].map(rect),
    scroll: [document.documentElement.scrollWidth,document.documentElement.scrollHeight,document.querySelector('main').scrollWidth,document.querySelector('main').clientWidth],
    filter: getComputedStyle(document.querySelector('.app')).filter,
   };
  });
  const before=await measure();
  await main.getByRole('button', { name: harness.text('Edit'), exact: true }).click();
  await page.locator('.win[data-role=editor][data-state=open]').waitFor();
  await expect(main.locator('.main-content')).toHaveClass(/editor-blocked/);
  await expect(main.locator('.app')).toHaveCSS('filter','blur(3px) brightness(0.72)');
  await expect(ed.locator('.editor-main')).toHaveCSS('filter','none');
  const during=await measure();
  assert.deepEqual(during.rects,before.rects,'open layout shift');
  assert.deepEqual(during.scroll,before.scroll,'open scrollbar shift');
  await page.screenshot({path:path.join(out,`${lang}-${scale}-open.png`)});
  await main.locator('.app').screenshot({path:path.join(out,`${lang}-${scale}-main-blurred.png`)});
  await frame.evaluate(() => window.__editorTestStore.mainEnabled = true);
  await frame.evaluate(() => window.__editorTestStore.api.call('main.syncEnabled'));
  await expect(main.locator('.main-content')).toHaveClass(/editor-blocked/);
  await ed.getByRole('button',{name:harness.text('Close'),exact:true}).click();
  await page.locator('.win[data-role=editor]').waitFor({state:'detached'});
  await expect(main.locator('.main-content')).not.toHaveClass(/editor-blocked/);
  await expect(main.locator('.app')).toHaveCSS('filter','none');
  const after=await measure();
  assert.deepEqual(after.rects,before.rects,'close layout shift');
  assert.deepEqual(after.scroll,before.scroll,'close scrollbar shift');
  await page.screenshot({path:path.join(out,`${lang}-${scale}-closed.png`)});
  assert.deepEqual(errors,[]);
  results.push({lang,scale,before,during,after,errors,earlyModalityResync:true,editorFilter:'none'});
  await page.close();
 }
 fs.writeFileSync(path.join(out,'results.json'),JSON.stringify(results,null,2)+'\n');
 console.log(`PASS: ${results.length} language/scale combinations; blur, close, early modality resync, content boxes and scrollbars`);
} finally { await browser.close(); }
