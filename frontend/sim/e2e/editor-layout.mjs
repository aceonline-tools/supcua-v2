// Headless list-first editor in the simulator: supported sizes, fit (only the action list scrolls, nothing clipped),
// inline editors, add menus, capture controls, visible-without-hover row actions, and the native self-test probes verbatim.
// PLAYWRIGHT_DIR=<installation> node editor-layout.mjs <sim URL> <evidence dir> [en|vi]
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { launch, session, fixture5, fixture30, FIT_JS, problems, SCREENS, SCALES, TASKBAR } from './editor-lib.mjs';
const [base = 'http://127.0.0.1:5741', out = '/tmp/editor-layout', lang = 'vi'] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
// The native self-test selectors run verbatim, so layout changes cannot leave the Windows probes stale.
const nativeSource = fs.readFileSync(new URL('../../../ui/selftest_e1c_windows.go', import.meta.url), 'utf8');
const nativeProbe = (name) => {
  const declaration = nativeSource.split('const ' + name + ' = ')[1];
  assert.ok(declaration, 'native probe missing ' + name);
  return [...declaration.split('\n\n')[0].matchAll(/`([^`]*)`|(edCardSlackJS|edLayoutJS|edAddSlackJS)/g)].map((t) => t[1] ?? nativeProbe(t[2])).join('');
};
const NATIVE = Object.fromEntries(['edLayoutJS', 'edCardSlackJS', 'edAddSlackJS', 'edIntrinsicJS', 'edMetricsJS', 'edReachJS'].map((n) => [n, nativeProbe(n)]));
const inRange = (v, lo, hi) => v >= lo && v <= hi;
const browser = await launch();
const evidence = [];
try {
  for (const [screen, width, height] of SCREENS) for (const scaling of SCALES) {
    const work = [width, height - TASKBAR[scaling]];
    const s = await session(browser, base, { lang, scaling, screen: [width, height] });
    const { ed, shell, frame, settle, L, page } = s;
    const rec = { lang, screen, scaling, work };
    const fit = async (tag) => { const m = await frame().evaluate(FIT_JS); assert.deepEqual(problems(m, tag), [], `${screen}/${scaling}/${lang} ${tag}`); return m; };
    const geom = () => frame().evaluate(() => { const r = (q) => { const e = document.querySelector(q).getBoundingClientRect(); return [e.top, e.height, e.width].map(Math.round); }; return { head: r('.ea-head'), bar: r('.ea-toolbar'), foot: r('.ea-foot') }; });

    // header: Enabled label toggles without moving anything; titles carry an aligned icon; three constant rows
    const enabled = ed.getByRole('switch', { name: L('Enabled:').replace(/:$/, ''), exact: true });
    const before = await enabled.getAttribute('aria-checked'), g0 = await geom();
    await ed.locator('label[for="ed-enabled"]').click();
    assert.notEqual(await enabled.getAttribute('aria-checked'), before, 'visible Enabled label does not toggle');
    await ed.locator('label[for="ed-enabled"]').click();
    assert.deepEqual(await geom(), g0, 'Enabled moves layout');
    const titles = await frame().evaluate(() => [...document.querySelectorAll('#editor-root h1,#editor-root h3')].map((h) => { const i = h.querySelector('svg'), t = h.querySelector('span'), a = i.getBoundingClientRect(), b = t.getBoundingClientRect(); return { text: t.textContent, size: [a.width, a.height], gap: b.left - a.right, offset: Math.abs((a.top + a.bottom - b.top - b.bottom) / 2), hidden: i.getAttribute('aria-hidden'), weight: getComputedStyle(t).fontWeight }; }));
    assert.ok(titles.length >= 1 && titles.every((t) => t.size.every((v) => v === 14) && t.gap === 6 && t.offset < .5 && t.hidden === 'true'), JSON.stringify(titles));

    // 5 actions, then the open size is the pure measured size and fits the work area
    await s.setActions(fixture5());
    await s.close(); await s.open();
    const outer = await shell.getAttribute('data-outer'), [ow, oh] = outer.split('x').map(Number);
    assert.ok(ow <= work[0] && oh <= work[1], 'window exceeds work area');
    rec.few = await fit('5 actions');
    await shell.screenshot({ path: path.join(out, `${lang}-${screen}-${scaling}-5.png`) });
    const nIntrinsic = await frame().evaluate(NATIVE.edIntrinsicJS);
    assert.equal(nIntrinsic.blank.length, 2); assert.ok(nIntrinsic.blank.every((g) => inRange(g, 6, 10)), 'zone slack ' + nIntrinsic.blank);

    // 30 actions: only the list scrolls
    await s.setActions(fixture30());
    rec.many = await fit('30 actions');
    assert.ok(rec.many.list.scroll > rec.many.list.client, 'list does not scroll with 30 actions');
    assert.equal(rec.many.rowH, 28);
    const nLayout = await frame().evaluate(NATIVE.edLayoutJS), nSlack = await frame().evaluate(NATIVE.edCardSlackJS), nAdd = await frame().evaluate(NATIVE.edAddSlackJS);
    assert.ok(nLayout.equal && nLayout.singleRow, JSON.stringify(nLayout));
    assert.equal(nSlack.length, 2); assert.ok(nSlack.every((g) => inRange(g, 6, 10)), JSON.stringify(nSlack));
    assert.equal(nAdd.length, 4); assert.ok(nAdd.every((g) => inRange(g, 6, 8)) && Math.max(...nAdd) - Math.min(...nAdd) <= 1, JSON.stringify(nAdd));
    const nReach = await frame().evaluate(NATIVE.edReachJS), nMetrics = await frame().evaluate(NATIVE.edMetricsJS);
    assert.ok(nReach.checked > 0 && nReach.unreachable.length === 0, JSON.stringify(nReach));
    assert.ok(nMetrics.body && nMetrics.body[0] <= nMetrics.body[1] + 1 && nMetrics.body[2] <= nMetrics.body[3] + 1, 'non-list body overflows ' + nMetrics.body);
    assert.ok(nMetrics.layout.equal && nMetrics.layout.singleRow && nMetrics.addGaps.length === 4, JSON.stringify(nMetrics.layout));
    await shell.screenshot({ path: path.join(out, `${lang}-${screen}-${scaling}-30.png`) });

    // controls that are visible without hovering: row actions on every row, selected or not; the add menus; none hidden by CSS
    const rowActions = await frame().evaluate(() => [...document.querySelectorAll('.ea .action-row')].map((r) => [...r.querySelectorAll('.ea-btns button, .grip')].map((b) => { const st = getComputedStyle(b), x = b.getBoundingClientRect(), p = getComputedStyle(b.closest('.ea-btns') ?? b); return st.visibility === 'visible' && p.visibility === 'visible' && st.display !== 'none' && x.width > 0 && Number(st.opacity) >= .3; })).flat());
    assert.ok(rowActions.length >= 4 * 30 && rowActions.every(Boolean), 'row actions are hidden without hover');
    const menus = await frame().evaluate(() => [...document.querySelectorAll('.ea-menubtn')].map((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height > 0 && getComputedStyle(b).visibility === 'visible'; }));
    assert.deepEqual(menus, [true, true, true, true]);
    await ed.locator('.action-row').nth(3).click({ position: { x: 150, y: 14 } }); await settle();
    const hoverFree = await frame().evaluate(() => [...document.querySelectorAll('.ea .action-row')].slice(0, 8).map((r) => ({ sel: r.classList.contains('selected'), btns: [...r.querySelectorAll('.ea-btns button')].map((b) => [b.getAttribute('aria-label'), b.disabled, getComputedStyle(b).opacity]) })));
    if (screen === 'fhd' && scaling === 100) await shell.screenshot({ path: path.join(out, `${lang}-hover-free.png`) });
    rec.hoverFree = hoverFree.slice(0, 5);

    // selecting / hovering a row never moves any row: 0 px shift
    const tops = () => frame().evaluate(() => [...document.querySelectorAll('.ea .action-row')].map((r) => Math.round(r.getBoundingClientRect().top * 10) / 10));
    const t0 = await tops();
    for (const i of [0, 1, 4, 6, 2]) { await ed.locator('.action-row').nth(i).hover(); assert.deepEqual(await tops(), t0, `hover row ${i} shifts`); await ed.locator('.action-row').nth(i).click({ position: { x: 150, y: 14 } }); await settle(); assert.deepEqual(await tops(), t0, `select row ${i} shifts`); }

    // add menus stay inside the window and hold every item
    for (const m of ['mouse', 'keyboard', 'wait', 'lock']) {
      await ed.locator(`[data-menu=${m}]`).click(); await settle();
      const r = await frame().evaluate(() => { const e = document.querySelector('.ea-menu').getBoundingClientRect(), items = [...document.querySelectorAll('.ea-menu button')]; return { inside: e.left >= 0 && e.right <= innerWidth && e.top >= 0 && e.bottom <= innerHeight, cut: items.filter((b) => b.scrollWidth > b.clientWidth + 1).length, n: items.length, box: [e.left, e.top, e.right, e.bottom].map(Math.round) }; });
      assert.ok(r.inside && r.cut === 0 && r.n >= 3, `menu ${m} ${JSON.stringify(r)}`);
      await page.keyboard.press('Escape');
    }

    // separate hotkeys: the three-row header keeps its size, no window change; capture controls keep one size across empty / set / recording
    await ed.getByLabel(L('Separate'), { exact: true }).check(); await settle();
    rec.separate = await fit('separate hotkeys');
    assert.equal(await shell.getAttribute('data-outer'), outer, 'Separate changes the window');
    const gs = await geom(); assert.deepEqual(gs.head, g0.head, 'Separate changes header size');
    const kcSize = () => frame().evaluate(() => [...document.querySelectorAll('.ea-head .kc')].map((k) => { const v = k.querySelector('.kc-val').getBoundingClientRect(), b = k.querySelector('button.hk-rec-btn').getBoundingClientRect(); return [v.width, v.height, b.width, b.height].map((x) => Math.round(x * 10) / 10); }));
    const kc0 = await kcSize();
    await ed.locator('[data-testid=editor-hotkey-start]').click(); await settle();
    assert.deepEqual(await kcSize(), kc0, 'recording changes capture control size');
    await page.keyboard.press('Escape'); await settle();
    await ed.getByLabel(L('Toggle'), { exact: true }).check(); await settle();
    await ed.locator('[data-testid=editor-hotkey-toggle]').click(); await settle();
    assert.ok((await kcSize()).length === 1);
    await page.keyboard.press('Escape'); await settle();

    // inline editors: every parameterized row type fits without clipping, keeps its 28 px row, and the key-press editor records
    const idxs = [0, 1, 2, 3, 4, 6, 23, 24, 26];
    for (const i of idxs) {
      await ed.locator('.action-row').nth(i).scrollIntoViewIfNeeded(); await ed.locator('.action-row').nth(i).click({ position: { x: 150, y: 14 } }); await settle();
      const m = await fit('edit row ' + (i + 1)); assert.equal(m.rowH, 28);
      const h = await frame().evaluate((n) => document.querySelectorAll('.ea .action-row')[n].getBoundingClientRect().height, i); assert.equal(h, 28);
    }
    await ed.locator('.action-row').nth(3).click({ position: { x: 150, y: 14 } }); await settle();
    const rk = ed.locator('.action-row.selected button[aria-label]').filter({ hasText: L('Record') });
    const sizeBefore = await rk.evaluate((e) => { const r = e.getBoundingClientRect(); return [r.width, r.height]; });
    await rk.click(); await settle();
    assert.deepEqual(await rk.evaluate((e) => { const r = e.getBoundingClientRect(); return [r.width, r.height]; }), sizeBefore, 'Record button changes size while recording');
    await fit('key-press recording');
    if (screen === 'fhd' && scaling === 100) await shell.screenshot({ path: path.join(out, `${lang}-key-press-recording.png`) });
    await page.keyboard.press('Escape'); await settle();

    // a description the row cell cuts is shown in full in the footer, readable without hover; the footer never clips its text
    const longKeys = Array.from({ length: 32 }, () => ({ key: 'a', mods: ['ctrl', 'shift'] }));
    await s.setActions([{ type: 'key_press', keys: longKeys, key_delay_ms: 50 }, ...fixture5()]);
    await ed.locator('.action-row').first().click({ position: { x: 150, y: 14 } }); await settle();
    const footH0 = await frame().evaluate(() => document.querySelector('.ea-foot').getBoundingClientRect().height);
    await frame().evaluate(() => new Promise((r) => setTimeout(r, 100))); await settle();
    const foot = await frame().evaluate(() => { const n = document.querySelector('.ea-foot .ea-note'), b = document.querySelector('.ea-showall'); return { text: n.textContent, cutBox: n.scrollWidth > n.clientWidth + 1, scrolls: getComputedStyle(n).overflowY !== 'hidden' || n.scrollHeight > n.clientHeight + 1, btnOff: b.disabled, btnVisible: getComputedStyle(b).visibility, h: document.querySelector('.ea-foot').getBoundingClientRect().height }; });
    assert.ok(/ctrl\+shift\+a/i.test(foot.text), 'cut description is not promoted to the footer: ' + foot.text.slice(0, 40));
    assert.equal(foot.scrolls, false, 'the footer note must not be a scroll area');
    assert.equal(foot.cutBox, true); assert.equal(foot.btnOff, false); assert.equal(foot.btnVisible, 'visible');
    assert.equal(foot.h, footH0, 'footer height jumps');
    await ed.locator('.ea-showall').click(); await settle();
    const pop = await frame().evaluate(() => { const e = document.querySelector('#ea-full').getBoundingClientRect(); return { text: document.querySelector('#ea-full').textContent, inside: e.left >= 0 && e.right <= innerWidth && e.top >= 0 && e.bottom <= innerHeight }; });
    assert.ok(pop.inside && /ctrl\+shift\+a/i.test(pop.text) && pop.text.length > foot.text.length - 1, 'Show all popover ' + JSON.stringify(pop.inside));
    if (screen === 'fhd' && scaling === 100) await shell.screenshot({ path: path.join(out, `${lang}-footer-show-all.png`) });
    await page.keyboard.press('Escape'); await settle();
    assert.equal(await ed.locator('#ea-full').count(), 0);
    assert.equal(await frame().evaluate(() => document.querySelector('.ea-foot').getBoundingClientRect().height), footH0);

    // reopening and a New Script keep the same measured size
    await s.close(); await s.open();
    assert.equal(await shell.getAttribute('data-outer'), outer, 'reopen changes the window ' + [screen, scaling].join('/'));
    assert.deepEqual(s.errors, []);
    rec.outer = outer; rec.native = { nIntrinsic, nSlack, nAdd, nLayout };
    evidence.push(rec);
    await s.closePage();
  }
} finally { fs.writeFileSync(path.join(out, `layout-results-${lang}.json`), JSON.stringify(evidence, null, 1)); await browser.close(); }
console.log(JSON.stringify(evidence.map(({ lang, screen, scaling, outer, many }) => ({ lang, screen, scaling, outer, rows: many.visibleRows }))));
