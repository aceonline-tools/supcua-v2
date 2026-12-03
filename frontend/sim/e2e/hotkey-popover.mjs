// Headless: the "show all" popovers (script list hotkey column, editor Start/Stop) are fully visible inside the viewport,
// on the last list row at the main-window minimum size and near the editor window edge, in en and vi.
// PLAYWRIGHT_DIR=<dir with node_modules/playwright> [PW_CHROME=<exe>] node hotkey-popover.mjs <sim URL> <shots dir>
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { RULES, cssViewport, dpiOf, workArea } from '../src/sizing.ts';
import { launch, session } from './editor-lib.mjs';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const [sim = 'http://127.0.0.1:5731', shots = '/tmp/hotkey-popover'] = process.argv.slice(2);
fs.mkdirSync(shots, { recursive: true });
const { createServer } = await import(createRequire(path.join(root, 'package.json')).resolve('vite'));
const server = await createServer({ root, logLevel: 'error', server: { host: '127.0.0.1', port: 5794, strictPort: true } });
await server.listen();
const browser = await launch();
const inside = (r, w, h) => r.left >= 0 && r.top >= 0 && r.right <= w && r.bottom <= h;
const rows = [];
try {
  for (const scaling of [100, 125, 150]) {
    const dpi = dpiOf(scaling), [mw, mh] = RULES.current.minSize(dpi, workArea(scaling)), vp = cssViewport(mw, mh, dpi);
    const ctx = await browser.newContext({ viewport: { width: vp.w, height: vp.h }, deviceScaleFactor: scaling / 100 });
    await ctx.route(/\/src\/main\.ts(\?.*)?$/, async (route) => { const r = await route.fetch(); await route.fulfill({ response: r, body: (await r.text()).replace('const store = new AppStore(client, role);', 'const store = window.__store = new AppStore(client, role);') }); });
    const page = await ctx.newPage();
    await page.goto('http://127.0.0.1:5794/'); await page.waitForFunction(() => window.__store?.loaded); await page.locator('#boot').waitFor({ state: 'detached' });
    for (const lang of ['en', 'vi']) {
      await page.evaluate(async (l) => { (await import('/src/i18n/index.ts')).i18n.set(l); for (const s of window.__store.scripts) s.hotkey_label = 'Ctrl + Alt + Shift + PageDown → Ctrl + Alt + Shift + PageUp'; }, lang);
      await page.waitForTimeout(250);
      await page.evaluate(() => { const m = document.querySelector('main'); m.scrollTop = m.scrollHeight; });
      const last = page.locator('.tr.row').last();
      await last.scrollIntoViewIfNeeded();
      const more = last.locator('.hk-more');
      await more.waitFor();
      await more.click();
      const pop = page.locator('body > .kc-pop');
      await pop.waitFor();
      const r = await pop.evaluate((e) => { const b = e.getBoundingClientRect(); return { left: b.left, top: b.top, right: b.right, bottom: b.bottom, w: innerWidth, h: innerHeight }; });
      assert.ok(inside(r, r.w, r.h), `${scaling}/${lang} last-row popover outside the viewport ${JSON.stringify(r)}`);
      await page.screenshot({ path: path.join(shots, `last-row-${lang}-${scaling}.png`) });
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('body > .kc-pop').count(), 0, 'Escape did not close the popover');
      assert.equal(await more.evaluate((e) => document.activeElement === e), true, 'focus did not return to the chevron');
      // a scroll of the list closes it (its row may have moved away)
      await more.click(); await pop.waitFor();
      await page.evaluate(() => { document.querySelector('main').scrollTop -= 24; });
      await page.locator('body > .kc-pop').waitFor({ state: 'detached', timeout: 3000 });
      rows.push({ surface: 'list-last-row', scaling, lang, viewport: [r.w, r.h], popover: r });
    }
    await ctx.close();
  }
  const W = { key: 'pagedown', modifiers: ['ctrl', 'alt', 'shift'] };
  for (const lang of ['en', 'vi']) for (const [scaling, screen] of [[100, [1920, 1080]], [150, [1366, 768]]]) {
    const s = await session(browser, sim, { lang, scaling, screen });
    const { ed, frame, settle, L, page } = s;
    await ed.getByRole('button', { name: L('Raw JSON'), exact: true }).click();
    const input = ed.getByLabel(L('Script JSON')), o = JSON.parse(await input.inputValue());
    Object.assign(o, { hotkey_mode: 'separate', start_hotkey: W, stop_hotkey: W });
    await input.fill(JSON.stringify(o));
    await ed.getByRole('button', { name: L('Apply'), exact: true }).click(); await ed.getByRole('dialog').waitFor({ state: 'detached' });
    await settle();
    const more = ed.locator('.ea-keys .kc-more').last();
    await more.click();
    const r = await frame().evaluate(() => { const b = document.querySelector('body > .kc-pop').getBoundingClientRect(); return { left: b.left, top: b.top, right: b.right, bottom: b.bottom, w: innerWidth, h: innerHeight }; });
    assert.ok(inside(r, r.w, r.h), `${scaling}/${lang} header popover outside the viewport ${JSON.stringify(r)}`);
    await ed.locator('#editor-root').screenshot({ path: path.join(shots, `header-${lang}-${scaling}.png`) });
    // keyboard focus moving to Raw JSON closes the popup; one Escape then closes the modal it opens
    const id = await more.getAttribute('aria-controls');
    assert.equal(await frame().evaluate((i) => document.getElementById(i)?.classList.contains('kc-pop') ?? false, id), true, 'aria-controls does not point at the popup');
    const raw = ed.getByRole('button', { name: L('Raw JSON'), exact: true });
    await raw.focus();
    assert.equal(await frame().evaluate(() => document.querySelectorAll('body > .kc-pop').length), 0, 'popup stayed open after focus moved');
    await page.keyboard.press('Enter');
    await ed.getByRole('dialog').waitFor();
    await page.keyboard.press('Escape');
    await ed.getByRole('dialog').waitFor({ state: 'detached', timeout: 3000 });
    rows.push({ surface: 'editor-stop', scaling, lang, popover: r });
    await s.closePage();
  }
} finally {
  fs.writeFileSync(path.join(shots, 'measurements.json'), JSON.stringify(rows, null, 2) + '\n');
  await browser.close(); await server.close();
}
console.log(`PASS: ${rows.length} show-all popovers fully inside the viewport (list last row at the main minimum, editor Stop), Escape closes and returns focus`);
