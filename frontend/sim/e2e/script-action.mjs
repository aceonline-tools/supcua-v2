// The Script action row, headless: add it from the Add Action menu, pick a script by name, see the name in display mode.
// PLAYWRIGHT_DIR=<installation> node script-action.mjs <sim URL> <evidence dir> [--assert]
import fs from 'node:fs';
import assert from 'node:assert/strict';
import { launch, session } from './editor-lib.mjs';
const [base = 'http://127.0.0.1:5790', out = '/tmp/script-action', flag] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await launch();
const s = await session(browser, base, { lang: 'en' });
await s.setActions([{ type: 'delay', ms: 100 }]);
const clip = async (name) => {
  const fr = await s.frame().frameElement();
  const off = await fr.boundingBox();
  await s.page.screenshot({ path: `${out}/${name}.png`, clip: { x: off.x, y: off.y + 120, width: 860, height: 140 } });
};
await s.ed.locator('button[data-menu="wait"]').click();
await s.ed.getByRole('menuitem', { name: 'Script', exact: true }).click();
await s.settle();
const picker = s.ed.locator('select.ea-scr');
const names = await picker.locator('option').allTextContents();
await clip('1-added-unset');
await picker.selectOption({ label: 'Shield refresh' });
await s.settle();
await clip('2-picked');
const stored = await s.actions();
await s.frame().evaluate(() => { window.__editorTestStore.editor.selected = -1; document.activeElement?.blur?.(); });
await s.settle();
const shown = await s.ed.locator('.ea-view .ea-scrv').allTextContents();
await clip('3-display-by-name');
const ownName = 'Defense buff';
const result = { names, stored, shown, errors: s.errors };
fs.writeFileSync(`${out}/script-action.json`, JSON.stringify(result, null, 1));
console.log(JSON.stringify(result));
if (flag === '--assert') {
  assert.equal(names[0], 'Choose a script…');
  assert.ok(!names.includes(ownName), 'the edited script must not be offered');
  assert.ok(names.includes('Shield refresh'));
  assert.deepEqual(stored[1], { type: 'run_script', script_id: 'b2' });
  assert.deepEqual(shown, ['Shield refresh']);
  assert.deepEqual(s.errors, []);
}
await browser.close();
