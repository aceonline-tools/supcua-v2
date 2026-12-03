// Headless regression coverage for the list-first editor: all 21 grouped add items, insert-after-selection, inline edit commit/cancel,
// row actions and keyboard moves, drag reorder, draft checkpoints, Close/reopen, capture geometry, Enabled. en/vi, natural and clamped (HD150).
// PLAYWRIGHT_DIR=<installation> node editor-interactions.mjs <sim URL> <evidence dir>
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { languageHarness } from './editor-i18n.mjs';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const [base = 'http://127.0.0.1:5741', out = '/tmp/editor-interactions'] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await chromium.launch({ headless: true, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) }), results = [];
const CASES = [
  ['mouse', 'Move', { type: 'mouse_move', x: 123, y: 456 }], ['mouse', 'Left Click', { type: 'mouse_left_click' }], ['mouse', 'Right Click', { type: 'mouse_right_click' }],
  ['mouse', 'Left Double', { type: 'mouse_left_double' }], ['mouse', 'Right Double', { type: 'mouse_right_double' }], ['mouse', 'Left Down', { type: 'mouse_left_down' }],
  ['mouse', 'Right Down', { type: 'mouse_right_down' }], ['mouse', 'Left Up', { type: 'mouse_left_up' }], ['mouse', 'Right Up', { type: 'mouse_right_up' }],
  ['mouse', 'Store Pos', { type: 'mouse_store_pos' }], ['mouse', 'Move Stored', { type: 'mouse_move_stored' }],
  ['keyboard', 'Press', { type: 'key_press', key: 'a' }], ['keyboard', 'Key Down', { type: 'key_down', key: 'a' }], ['keyboard', 'Key Up', { type: 'key_up', key: 'a' }],
  ['wait', 'Wait', { type: 'delay', ms: 100 }], ['wait', 'Start Loop', { type: 'loop', count: 1 }], ['wait', 'End Loop', { type: 'loop_end' }],
  ['lock', 'Lock Mouse', { type: 'lock_mouse' }], ['lock', 'Unlock Mouse', { type: 'unlock_mouse' }], ['lock', 'Lock Keyboard', { type: 'lock_keyboard' }], ['lock', 'Unlock Keyboard', { type: 'unlock_keyboard' }],
];
try {
  for (const lang of ['en', 'vi']) for (const clamped of [false, true]) {
    const h = languageHarness(lang), L = h.text, page = await browser.newPage({ viewport: { width: 1920, height: 1080 } }), errors = [];
    page.on('pageerror', (e) => errors.push(String(e)));
    await h.expose(page);
    await page.route('**/src/api/mockHub.ts*', async (route) => { const response = await route.fetch(), body = await response.text(); await route.fulfill({ response, body: body.replace('this.backend = new MockBackend(seed);', 'this.backend = new MockBackend(seed); window.__interactionBackend = this.backend;') }); });
    await page.goto(`${base}/?s=${clamped ? 150 : 100}${clamped ? '&workw=1366&workh=696' : ''}`);
    await h.initialize(page);
    const main = page.frameLocator('iframe[data-role=main]'), ed = page.frameLocator('iframe[data-role=editor]'), shell = page.locator('.win[data-role=editor]');
    const frame = () => page.frames().find((f) => f.url().includes('window=editor'));
    const store = (fn, arg) => frame().evaluate(fn, arg);
    const actions = () => store(() => JSON.parse(JSON.stringify(window.__editorTestStore.editor.script.actions)));
    const settle = () => store(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
    async function open() { await main.getByText('Defense buff', { exact: true }).click(); await main.getByRole('button', { name: L('Edit'), exact: true }).click(); await page.locator('.win[data-role=editor][data-state=open]').waitFor(); }
    async function rawActions(a) { await ed.getByRole('button', { name: L('Raw JSON'), exact: true }).click(); const input = ed.getByLabel(L('Script JSON')), sc = JSON.parse(await input.inputValue()); sc.actions = a; await input.fill(JSON.stringify(sc)); await ed.getByRole('button', { name: L('Apply'), exact: true }).click(); await ed.getByRole('dialog').waitFor({ state: 'detached' }); await store(() => { window.__editorTestStore.editor.selected = -1; }); await settle(); }
    const rowBtn = (i, label) => ed.locator('.action-row').nth(i).getByRole('button', { name: L(label), exact: true });
    await open();
    await store(() => { window.__editorTestStore.editor.mouse = { x: 123, y: 456 }; });
    await rawActions([]);

    // every add item, each from its always-visible menu; with nothing selected the first appends, then each lands after the selected (new) row
    for (const [menu, label, expected] of CASES) {
      const before = (await actions()).length;
      await ed.locator(`[data-menu=${menu}]`).click();
      await ed.getByRole('menuitem', { name: L(label), exact: true }).click();
      if (menu === 'keyboard') {
        // a keyboard row appears at once as a pending row (outside the script) and is real only with its key; Esc removes it
        await frame().waitForFunction(() => window.__editorTestStore.editor.capturing);
        assert.equal(await ed.locator('.action-row.pending-row.selected').count(), 1, label + ' pending row not shown at once');
        assert.equal((await actions()).length, before, label + ' inserted a keyless row');
        await page.keyboard.press('Escape'); await settle();
        assert.equal((await actions()).length, before, label + ' Esc inserted a row');
        assert.equal(await ed.locator('.pending-row').count(), 0, label + ' Esc left the pending row');
        await ed.locator('[data-menu=keyboard]').click(); await ed.getByRole('menuitem', { name: L(label), exact: true }).click();
        await frame().waitForFunction(() => { const e = window.__editorTestStore.editor; return e.capturing && e.curId !== null && !e.capturePending(); });
        await store(() => { const e = window.__editorTestStore.editor; e.onCaptureEvent('key', { capture_id: e.curId, key: 'a', mods: [] }); });
        if (menu === 'keyboard' && label === 'Press') await ed.locator('.pending-row .ea-rec').click();
      }
      await store((n) => new Promise((r, j) => { const t0 = Date.now(), t = setInterval(() => { if (window.__editorTestStore.editor.script.actions.length === n) { clearInterval(t); r(); } else if (Date.now() - t0 > 5000) { clearInterval(t); j(new Error('row not inserted')); } }, 20); }), before + 1);
      assert.deepEqual((await actions()).at(-1), expected, label);
      assert.equal(await store(() => window.__editorTestStore.editor.selected), before, label + ' selection');
    }
    // actual draft autosave/checkpoint, then save-on-close and persistence on reopen
    await page.waitForFunction(() => window.__interactionBackend.calls.some((c) => c.method === 'editor.checkpoint' && c.params.script.actions.length === 21));
    await ed.getByRole('button', { name: L('Close'), exact: true }).click(); await shell.waitFor({ state: 'detached' }); await open();
    assert.equal((await actions()).length, 21);

    // insert after the selection (not at the end)
    await rawActions(Array.from({ length: 6 }, (_, i) => ({ type: 'delay', ms: 100 + i })));
    await ed.locator('.action-row').nth(1).click({ position: { x: 150, y: 14 } }); await settle();
    assert.match(await ed.locator('.ea-insert').textContent(), /2/);
    await ed.locator('[data-menu=mouse]').click(); await ed.getByRole('menuitem', { name: L('Left Click'), exact: true }).click(); await settle();
    assert.deepEqual((await actions()).map((a) => a.ms ?? a.type).slice(0, 4), [100, 101, 'mouse_left_click', 102]);

    // inline edit: commit on input, autosave, Esc cancels back to the selected-time value
    await rawActions(Array.from({ length: 6 }, (_, i) => ({ type: 'delay', ms: 100 + i })));
    await ed.locator('.action-row').nth(2).click({ position: { x: 150, y: 14 } }); await settle();
    const num = ed.locator('.action-row.selected .ea-inline input[type=number]');
    await num.fill('777'); await settle();
    assert.equal((await actions())[2].ms, 777);
    await num.press('Escape'); await settle();
    assert.equal((await actions())[2].ms, 102, 'Esc does not cancel the edit');
    await num.fill('555'); await settle(); assert.equal((await actions())[2].ms, 555);
    await page.keyboard.press('Tab');
    await ed.locator('.action-row').nth(4).click({ position: { x: 150, y: 14 } }); await settle();
    assert.equal((await actions())[2].ms, 555, 'committed edit lost when the selection moved');

    // row actions: move up/down/delete by visible buttons, Alt+Arrow and Delete from the keyboard
    await rawActions(Array.from({ length: 6 }, (_, i) => ({ type: 'delay', ms: 100 + i })));
    await ed.locator('.action-row').nth(3).click({ position: { x: 150, y: 14 } }); await settle();
    await rowBtn(3, 'Up').click(); await settle();
    assert.deepEqual((await actions()).map((a) => a.ms), [100, 101, 103, 102, 104, 105]);
    assert.equal(await store(() => window.__editorTestStore.editor.selected), 2);
    await rowBtn(2, 'Down').click(); await settle();
    assert.deepEqual((await actions()).map((a) => a.ms), [100, 101, 102, 103, 104, 105]);
    await page.keyboard.press('Alt+ArrowUp'); await settle();
    assert.deepEqual((await actions()).map((a) => a.ms), [100, 101, 103, 102, 104, 105]);
    await page.keyboard.press('Alt+ArrowDown'); await settle();
    assert.deepEqual((await actions()).map((a) => a.ms), [100, 101, 102, 103, 104, 105]);
    await ed.locator('.action-row').nth(3).focus(); await page.keyboard.press('Delete'); await settle();
    assert.deepEqual((await actions()).map((a) => a.ms), [100, 101, 102, 104, 105]);
    assert.equal(await store(() => window.__editorTestStore.editor.selected), 3, 'selection after delete');
    await rowBtn(4, 'Delete').click(); await settle();
    assert.deepEqual((await actions()).map((a) => a.ms), [100, 101, 102, 104]);
    assert.equal(await store(() => window.__editorTestStore.editor.selected), 3);

    // drag order remains observable; the insert marker follows the drop
    await rawActions(Array.from({ length: 6 }, (_, i) => ({ type: 'delay', ms: 100 + i })));
    await ed.locator('.ea .list').evaluate((e) => { e.scrollTop = 0; });
    const grip = await ed.locator('.grip').first().boundingBox(), target = await ed.locator('.action-row').nth(2).boundingBox();
    await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2); await page.mouse.down();
    await page.mouse.move(target.x + target.width / 2, target.y + target.height - 2, { steps: 10 });
    await ed.locator('.drop-line').waitFor(); await page.mouse.up();
    await frame().waitForFunction(() => window.__editorTestStore.editor.script.actions[2].ms === 100);
    assert.deepEqual((await actions()).map((a) => a.ms), [101, 102, 100, 103, 104, 105]);
    assert.match(await ed.locator('.ea-insert').textContent(), /3/);

    // capture fields keep one height for empty, one key and long modifier displays
    const capture = [];
    for (const hk of [null, { modifiers: [], key: 'a' }, { modifiers: ['ctrl', 'shift', 'alt', 'win'], key: 'f12' }]) {
      await ed.getByRole('button', { name: L('Raw JSON'), exact: true }).click(); const input = ed.getByLabel(L('Script JSON')), sc = JSON.parse(await input.inputValue()); sc.toggle_hotkey = hk; await input.fill(JSON.stringify(sc)); await ed.getByRole('button', { name: L('Apply'), exact: true }).click(); await ed.getByRole('dialog').waitFor({ state: 'detached' });
      capture.push(await ed.locator('.ea-head .kc').evaluate((e) => [e.getBoundingClientRect().height, e.querySelector('.kc-val').getBoundingClientRect().height, e.querySelector('button.hk-rec-btn').getBoundingClientRect().width]));
    }
    assert.equal(new Set(capture.map((c) => c.join())).size, 1, 'capture control size varies ' + JSON.stringify(capture));

    // the sequence field keeps a stable height for 32 keys down to none
    await rawActions([{ type: 'key_press', keys: Array.from({ length: 32 }, () => ({ key: 'a', mods: ['ctrl', 'shift'] })), key_delay_ms: 50 }]);
    await ed.locator('.action-row').first().click({ position: { x: 150, y: 14 } }); await settle();
    const seq = ed.getByLabel(L('Key sequence'), { exact: true }), heights = [];
    for (const text of [Array.from({ length: 32 }, () => 'Ctrl+Shift+A').join(', '), 'a, b, c', 'a', '']) { await seq.fill(text); heights.push(await seq.evaluate((e) => e.getBoundingClientRect().height)); }
    assert.equal(new Set(heights).size, 1, "sequence heights " + heights);
    await seq.press('Escape');

    const enabled = ed.getByRole('switch', { name: L('Enabled:').replace(/:$/, ''), exact: true }), old = await enabled.getAttribute('aria-checked');
    await enabled.focus(); await page.keyboard.press('Space'); assert.notEqual(await enabled.getAttribute('aria-checked'), old);
    await page.waitForFunction((o) => window.__interactionBackend.calls.some((c) => c.method === 'editor.checkpoint' && String(c.params.script.enabled) !== o), old);
    await ed.getByRole('button', { name: L('Close'), exact: true }).click(); await shell.waitFor({ state: 'detached' }); await open();
    assert.notEqual(await enabled.getAttribute('aria-checked'), old);
    assert.deepEqual(errors, []);
    results.push({ lang, clamped, items: CASES.map(([m, l, a]) => ({ menu: m, label: l, action: a })), insertAfter: true, inlineEditCommitCancel: true, rowActions: true, keyboardMoveDelete: true, dragOrder: true, checkpoint: true, closeReopen: true, enabledSpacePersisted: true, capture, sequenceHeights: heights, errors });
    await page.close();
  }
} finally { fs.writeFileSync(path.join(out, 'interactions.json'), JSON.stringify(results, null, 2)); await browser.close(); }
console.log('PASS: all 21 grouped add items, insert-after-selection, inline edit commit/Esc, row buttons + Alt+Arrow/Delete, drag order, checkpoints, Close/reopen, capture geometry, Enabled; en/vi natural and clamped');
