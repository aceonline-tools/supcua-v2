// The main window's notice after a run fails (missing script target), headless: the host's `state` event carries last_error.
// PLAYWRIGHT_DIR=<installation> node run-failure-notice.mjs <sim URL> <evidence dir> [lang] [--assert]
import fs from 'node:fs';
import assert from 'node:assert/strict';
import { launch, session } from './editor-lib.mjs';
const [base = 'http://127.0.0.1:5790', out = '/tmp/run-failure-notice', lang = 'en', flag] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await launch();
const s = await session(browser, base, { lang, skipOpen: true });
const frame = s.page.frames().find((f) => f.url().includes('window=main')) ?? s.page.frames().find((f) => !f.url().includes('window=editor') && f.parentFrame());
const state = { global_active: true, running_id: '', running_name: '', editor_open: false, overlay: { enabled: true, visible: true, draggable: false, x: 40, y: 40 }, theme: 'dark', auto_active: { enabled: true, process_name: 'game.exe' }, mouse_locked: false, keyboard_locked: false };
// The shell owns the mock: post the host `state` event to the main iframe the way the shell does.
await s.page.evaluate((st) => document.querySelector('iframe[data-role=main]').contentWindow.postMessage({ supcua: 'event', name: 'state', payload: { ...st, last_error: { script: 'Super macro', code: 'missing_script', detail: 'deleted-id' } } }, '*'), state);
await s.page.waitForTimeout(300);
const text = await frame.locator('.notices .banner').first().textContent();
const fr = await s.page.locator('iframe[data-role=main]').boundingBox();
await s.page.screenshot({ path: `${out}/notice-${lang}.png`, clip: { x: fr.x, y: fr.y, width: fr.width, height: fr.height } });
await frame.locator('.notices .banner button').first().click();
const gone = (await frame.locator('.notices').count()) === 0;
console.log(JSON.stringify({ text, dismissed: gone, errors: s.errors }));
if (flag === '--assert') { assert.ok(/Super macro/.test(text)); assert.ok(gone); assert.deepEqual(s.errors, []); }
await browser.close();
