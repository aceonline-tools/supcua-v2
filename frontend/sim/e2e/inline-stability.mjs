// Display<->edit geometry of every inline-editable action type, headless. A real click on the displayed value must open the editor with that
// input exactly over the value (x, y, width, height), the row list must not move, and the input must hold focus; leaving edit mode is checked the same way.
// PLAYWRIGHT_DIR=<installation> node inline-stability.mjs <sim URL> <evidence dir> [tag] [--assert]
import fs from 'node:fs';
import assert from 'node:assert/strict';
import { launch, session } from './editor-lib.mjs';
const [base = 'http://127.0.0.1:5790', out = '/tmp/inline-stability', tag = 'run', flag] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const ACTIONS = [
  { type: 'delay', ms: 250 }, { type: 'mouse_move', x: 640, y: 360 }, { type: 'key_press', keys: [{ key: 'A', mods: ['Ctrl'] }] },
  { type: 'key_press', keys: ['space', 'a', 'd', 'f', 'g', 'h'].map((key) => ({ key, mods: [] })), key_delay_ms: 50 }, { type: 'key_down', key: 'W' }, { type: 'key_up', key: 'W' }, { type: 'wait_for_image', image: 'target.png', timeout_ms: 5000, use_found_position: true },
  { type: 'loop', count: 3 }, { type: 'delay', ms: 100 },
  { type: 'run_script', script_id: 'b2' }, { type: 'run_script', script_id: 'no-such-script' },
];
const rect = (b) => ({ x: b.x, y: b.y, w: b.width, h: b.height });
const PROBE = (n) => {
  const list = document.querySelector('.ea .list');
  const row = list.querySelectorAll('.action-row')[n];
  const cell = row.querySelector('.ea-cell');
  const r = (e) => { const b = e.getBoundingClientRect(); return { x: b.x, y: b.y, w: b.width, h: b.height }; };
  const live = cell.querySelector('.ea-inline [data-first]');
  const view = cell.querySelector('.ea-view [data-first]') ?? cell.querySelector('.ea-seqv') ?? cell.querySelector('.ea-scrv') ?? cell.querySelector('.ea-numv') ?? cell.querySelector('.ellip, .kcs');
  const first = live ?? view;
  const wrap = cell.querySelector('.ea-type');
  const ae = document.activeElement;
  return { tops: [...list.querySelectorAll('.action-row')].map((e) => e.getBoundingClientRect().top), scroll: list.scrollTop, mode: live ? 'edit' : 'display', first: first && r(first), label: wrap && r(wrap), cell: r(cell),
    focused: !!(live && ae && live.contains(ae) || ae === live), isInput: ae?.tagName === 'INPUT', caret: ae?.selectionStart ?? null, sel: ae?.selectionEnd ?? null };
};
const browser = await launch();
const s = await session(browser, base, { lang: 'en' });
await s.setActions(ACTIONS);
const res = [];
for (let i = 0; i < ACTIONS.length; i++) {
  await s.frame().evaluate(() => { window.__editorTestStore.editor.selected = -1; document.activeElement?.blur?.(); });
  await s.settle();
  const d = await s.frame().evaluate(PROBE, i);
  const fr = await s.frame().frameElement();
  const off = rect(await fr.boundingBox());
  const k = off.w / (await s.frame().evaluate(() => innerWidth)); // the sim scales the editor iframe to fit: frame CSS px -> page px
  await s.page.mouse.click(off.x + (d.first.x + Math.min(10, d.first.w / 2)) * k, off.y + (d.first.y + d.first.h / 2) * k);
  await s.settle();
  const e = await s.frame().evaluate(PROBE, i);
  await s.page.screenshot({ path: `${out}/${tag}-${String(i).padStart(2, '0')}-${ACTIONS[i].type}-edit.png`, clip: { x: off.x, y: off.y + d.cell.y - 30, width: 900, height: 90 } });
  await s.frame().evaluate(() => { window.__editorTestStore.editor.selected = -1; document.activeElement?.blur?.(); });
  await s.settle();
  const back = await s.frame().evaluate(PROBE, i);
  if (i === 0) await s.page.screenshot({ path: `${out}/${tag}-00-delay-display.png`, clip: { x: off.x, y: off.y + d.cell.y - 30, width: 900, height: 90 } });
  const maxTop = (a, b) => Math.max(...a.map((t, k) => Math.abs(t - b[k])));
  res.push({ type: ACTIONS[i].type, disp: d.first, edit: e.first, dx: e.first.x - d.first.x, dy: e.first.y - d.first.y, dw: e.first.w - d.first.w, dh: e.first.h - d.first.h, neighbourShift: maxTop(d.tops, e.tops), backShift: maxTop(d.tops, back.tops), backDx: back.first.x - d.first.x, backDy: back.first.y - d.first.y, mode: e.mode, focused: e.focused, caret: e.caret, sel: e.sel });
}
fs.writeFileSync(`${out}/${tag}.json`, JSON.stringify(res, null, 1));
const f = (n) => (Math.round(n * 10) / 10).toString().padStart(6);
console.log('type'.padEnd(15), '    dx    dy    dw    dh  nbrShift  backShift  mode  focused');
for (const x of res) console.log(x.type.padEnd(15), f(x.dx), f(x.dy), f(x.dw), f(x.dh), f(x.neighbourShift), f(x.backShift), ' ', x.mode, x.focused);
if (flag === '--assert') for (const x of res) { for (const k of ['dx', 'dy', 'dw', 'dh', 'neighbourShift', 'backShift', 'backDx', 'backDy']) assert.ok(Math.abs(x[k]) <= 1.01, `${x.type}.${k}=${x[k]}`); assert.equal(x.mode, 'edit'); assert.ok(x.focused, `${x.type} not focused`); }
await browser.close();
