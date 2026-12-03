// Shared headless harness for the list-first editor e2e scripts. Env: PLAYWRIGHT_DIR (dir with node_modules/playwright), optional PW_CHROME.
import { languageHarness } from './editor-i18n.mjs';
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
export const { chromium } = require('playwright');
export const launch = () => chromium.launch({ headless: true, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) });
const canonical = () => JSON.parse(fs.readFileSync(new URL('./fixtures.json', import.meta.url), 'utf8'));
export const fixture5 = () => canonical().slice(0, 5);
export const fixture30 = () => [0, 1, 2].flatMap(canonical);
export const TASKBAR = { 100: 48, 125: 60, 150: 72 };
export const SCREENS = [['fhd', 1920, 1080], ['hd', 1366, 768]];
export const SCALES = [100, 125, 150];

export async function session(browser, base, { lang = 'vi', scaling = 100, screen = [1920, 1080], isNew = false, setup = null, skipOpen = false } = {}) {
  const { text: L, expose, initialize } = languageHarness(lang);
  const page = await browser.newPage({ viewport: { width: 1920, height: 1080 } });
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  await expose(page);
  if (setup) await setup(page);
  await page.goto(`${base}/?s=${scaling}&workw=${screen[0]}&workh=${screen[1] - TASKBAR[scaling]}`);
  await initialize(page);
  const main = page.frameLocator('iframe[data-role=main]'), ed = page.frameLocator('iframe[data-role=editor]'), shell = page.locator('.win[data-role=editor]');
  const frame = () => page.frames().find((f) => f.url().includes('window=editor'));
  const settle = () => frame().evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  async function open() {
    if (isNew) await main.getByRole('button', { name: L('New'), exact: true }).click();
    else { await main.getByText('Defense buff', { exact: true }).click(); await main.getByRole('button', { name: L('Edit'), exact: true }).click(); }
    await page.locator('.win[data-role=editor][data-state=open]').waitFor();
    await settle();
  }
  async function close() { await ed.getByRole('button', { name: L('Close'), exact: true }).click(); await shell.waitFor({ state: 'detached' }); }
  async function setActions(actions) {
    await ed.getByRole('button', { name: L('Raw JSON'), exact: true }).click();
    const input = ed.getByLabel(L('Script JSON')), sc = JSON.parse(await input.inputValue());
    sc.actions = actions;
    await input.fill(JSON.stringify(sc));
    await ed.getByRole('button', { name: L('Apply'), exact: true }).click();
    await ed.getByRole('dialog').waitFor({ state: 'detached' });
    await frame().evaluate(() => { window.__editorTestStore.editor.selected = -1; document.querySelector('.ea .list').scrollTop = 0; });
    await settle();
  }
  const actions = () => frame().evaluate(() => JSON.parse(JSON.stringify(window.__editorTestStore.editor.script.actions)));
  if (!skipOpen) await open();
  return { page, ed, main, shell, frame, settle, L, lang, scaling, errors, open, close, setActions, actions, closePage: () => page.close() };
}

// Fit probe, run inside the editor frame: only the action list may scroll; nothing may be clipped, cut or overlapping.
export const FIT_JS = () => {
  const root = document.getElementById('editor-root'), list = document.querySelector('.ea .list'), lr = list.getBoundingClientRect();
  const vis = (e) => { const r = e.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
  const cls = (e) => (e.className?.baseVal ?? e.className) || e.tagName;
  const nonList = [...root.querySelectorAll('*')].filter(vis).filter((e) => !list.contains(e));
  const scrollports = [...root.querySelectorAll('*')].filter(vis).filter((e) => e !== list).filter((e) => { const s = getComputedStyle(e); return (/auto|scroll/.test(s.overflowY) && e.scrollHeight > e.clientHeight + 1) || (/auto|scroll/.test(s.overflowX) && e.scrollWidth > e.clientWidth + 1); }).map(cls);
  const clipped = nonList.filter((e) => { const r = e.getBoundingClientRect(); return r.right > innerWidth + .5 || r.bottom > innerHeight + .5 || r.left < -.5 || r.top < -.5; }).map(cls);
  const textCut = nonList.filter((e) => e.children.length === 0 && e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).overflow !== 'visible' && !e.matches('input,.ellip,.ea-note,kbd,.capture-text')).map((e) => cls(e) + ':' + e.textContent.trim().slice(0, 20));
  const rows = [...list.querySelectorAll('.action-row')];
  const full = rows.filter((e) => { const r = e.getBoundingClientRect(); return r.top >= lr.top - .1 && r.bottom <= lr.bottom + .1; }).length;
  const rowsOverflow = [...root.querySelectorAll('.ea-row,.ea-inline,.ea-toolbar,.ea-foot')].filter(vis).filter((e) => e.scrollWidth > e.clientWidth + 1).map(cls);
  const overlap = (() => { const kids = [...root.querySelectorAll('.ea-row,.ea-toolbar,.ea-foot')].flatMap((r) => [...r.children].filter(vis)); let n = 0; for (const a of kids) for (const b of kids) if (a !== b && !a.contains(b) && !b.contains(a)) { const x = a.getBoundingClientRect(), y = b.getBoundingClientRect(); if (x.left < y.right - 1 && y.left < x.right - 1 && x.top < y.bottom - 1 && y.top < x.bottom - 1) n++; } return n; })();
  return { viewport: [innerWidth, innerHeight], rootScroll: [root.scrollWidth, root.clientWidth, root.scrollHeight, root.clientHeight], doc: [document.documentElement.scrollWidth, document.documentElement.scrollHeight],
    list: { w: Math.round(lr.width), h: Math.round(lr.height), client: list.clientHeight, scroll: list.scrollHeight }, rowH: rows[0]?.getBoundingClientRect().height ?? 0, visibleRows: full, scrollports, clipped, textCut, rowsOverflow, overlap };
};
export function problems(m, tag) {
  const bad = [...m.scrollports.map((x) => 'scroll:' + x), ...m.clipped.map((x) => 'clip:' + x), ...m.rowsOverflow.map((x) => 'overflow:' + x), ...m.textCut.map((x) => 'cut:' + x)];
  if (m.rootScroll[0] > m.rootScroll[1] + 1 || m.rootScroll[2] > m.rootScroll[3] + 1) bad.push('root-overflow ' + m.rootScroll);
  if (m.doc[0] > m.viewport[0] || m.doc[1] > m.viewport[1]) bad.push('doc-overflow');
  if (m.overlap) bad.push('overlap:' + m.overlap);
  return bad.map((b) => `${tag}: ${b}`);
}
