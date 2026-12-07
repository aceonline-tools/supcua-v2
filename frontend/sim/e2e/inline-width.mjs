// Key sequence width in the inline list, headless: screenshots (display + edit) and measurements of a long key_press row at the default and the minimum editor width.
// Runs against the editor page of a sim dev server (`SIM_TAGS=none npm run sim`, the `current` port = SIM_PORT+4); widths are CSS px: 868 = the editor default client width, 720 = EDITOR_MIN_CSS.
// PLAYWRIGHT_DIR=<installation> [PW_CHROME=<chrome>] node inline-width.mjs <sim URL> <out dir> [tag] [--assert]
import fs from 'node:fs';
import assert from 'node:assert/strict';
import { launch } from './editor-lib.mjs';
const [base = 'http://127.0.0.1:5790', out = '/tmp/inline-width', tag = 'run', flag] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const SEQ = ['space', 'a', 'd', 'f', 'g'].map((key) => ({ key, mods: [] }));
const ACTIONS = [{ type: 'key_press', keys: SEQ, key_delay_ms: 50 }, { type: 'delay', ms: 100 }];
const MIN_CSS_W = 720;
const MEASURE = () => {
  const cell = document.querySelector('.action-row .ea-cell');
  const r = (e) => { if (!e) return null; const b = e.getBoundingClientRect(); return { x: b.x, y: b.y, w: b.width, h: b.height, r: b.right }; };
  const live = cell.querySelector('.ea-inline');
  const seq = cell.querySelector('.ea-seq, .ea-seqv');
  const kcs = cell.querySelector('.kcs');
  const kbds = [...cell.querySelectorAll('kbd')];
  const dgrp = cell.querySelector('.ea-dgrp');
  const inp = cell.querySelector('.ea-seq');
  const rec = cell.querySelector('.ea-rec');
  const root = cell.querySelector('.ea-inline, .ea-view');
  return { mode: live ? 'edit' : 'display', seq: r(seq), kcs: r(kcs), dgrp: r(dgrp), rec: r(rec), cell: r(cell), root: r(root),
    kbdVisible: kbds.filter((k) => k.getBoundingClientRect().right <= seq.getBoundingClientRect().right + 0.5).length, kbdTotal: kbds.length,
    inputOverflow: inp ? inp.scrollWidth - inp.clientWidth : null, rowOverflow: root.scrollWidth - root.clientWidth, listOverflow: document.querySelector('.ea .list').scrollWidth - document.querySelector('.ea .list').clientWidth,
    gap: dgrp.getBoundingClientRect().left - (rec ? rec.getBoundingClientRect().right : seq.getBoundingClientRect().right) };
};
const browser = await launch();
const ctx = await browser.newContext({ viewport: { width: 868, height: 520 } });
await ctx.route(/\/src\/main\.ts(\?.*)?$/, async (route) => {
  const res = await route.fetch();
  await route.fulfill({ response: res, body: (await res.text()).replace(/const store = new AppStore\(client, role\);/, 'const store = window.__store = new AppStore(client, role);') });
});
const page = await ctx.newPage();
await page.goto(`${base}/?window=editor`);
await page.waitForFunction(() => window.__store?.loaded === true, null, { timeout: 30000 });
await page.waitForSelector('#boot', { state: 'detached', timeout: 10000 }).catch(() => {});
const settle = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(r, 30)))));
await page.evaluate(async (actions) => { const { i18n } = await import('/src/i18n/index.ts'); i18n.set('en'); const e = window.__store.editor; e.script.actions = actions; e.selected = -1; }, ACTIONS);
const res = {};
for (const [name, w] of [['default', 868], ['min', MIN_CSS_W]]) {
  await page.setViewportSize({ width: w, height: 520 });
  await page.evaluate(() => { window.__store.editor.selected = -1; document.activeElement?.blur?.(); });
  await settle();
  const shot = async (state) => {
    const y = await page.evaluate(() => document.querySelector('.action-row .ea-cell').getBoundingClientRect().y);
    await page.screenshot({ path: `${out}/${tag}-keypress-${name}-${state}.png`, clip: { x: 0, y: Math.max(0, y - 14), width: w, height: 50 } });
  };
  const disp = await page.evaluate(MEASURE);
  await shot('display');
  await page.mouse.click(disp.seq.x + 10, disp.seq.y + disp.seq.h / 2);
  await settle();
  const edit = await page.evaluate(MEASURE);
  const focused = await page.evaluate(() => document.activeElement?.classList.contains('ea-seq'));
  await shot('edit');
  await page.locator('.action-row.selected .ea-rec').click();
  await settle();
  const rec = await page.evaluate(MEASURE);
  const recording = await page.evaluate(() => window.__store.editor.capturing === 'keys');
  await shot('recording');
  if (recording) { await page.locator('.action-row.selected .ea-rec').click(); await settle(); }
  res[name] = { cssW: w, disp, edit, rec, recording, focused };
}
fs.writeFileSync(`${out}/${tag}-width.json`, JSON.stringify(res, null, 1));
const n = (v) => Math.round(v);
for (const [name, v] of Object.entries(res)) console.log(name, `cssW=${v.cssW}`, `display seq.w=${n(v.disp.seq.w)} kbd ${v.disp.kbdVisible}/${v.disp.kbdTotal} gap=${n(v.disp.gap)}`, `edit seq.w=${n(v.edit.seq.w)} inputOverflow=${v.edit.inputOverflow} rowOverflow=${v.edit.rowOverflow}`);
if (flag === '--assert') for (const [name, v] of Object.entries(res)) {
  assert.ok(v.recording, `${name}: recording did not start`);
  assert.ok(Math.abs(v.rec.seq.x - v.edit.seq.x) <= 0.01 && Math.abs(v.rec.seq.w - v.edit.seq.w) <= 0.01, `${name}: sequence input moved/resized while recording (${v.edit.seq.w} -> ${v.rec.seq.w})`);
  assert.ok(v.rec.rowOverflow <= 0, `${name}: row overflows while recording`);
  assert.ok(v.focused, `${name}: input not focused`);
  assert.equal(v.disp.kbdVisible, v.disp.kbdTotal, `${name}: display shows ${v.disp.kbdVisible}/${v.disp.kbdTotal} keycaps`);
  
  assert.ok(v.edit.inputOverflow <= 0, `${name}: input scrolls by ${v.edit.inputOverflow}px`);
  assert.ok(Math.abs(v.edit.seq.w - v.disp.seq.w) <= 1.01 && Math.abs(v.edit.seq.x - v.disp.seq.x) <= 1.01, `${name}: edit input geometry differs from display`);
  assert.ok(v.disp.rowOverflow <= 0 && v.edit.rowOverflow <= 0 && v.disp.listOverflow <= 0, `${name}: row overflows`);
}
await browser.close();
