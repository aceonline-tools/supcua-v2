// The Mouse add-action menu grouped by button, headless, vi + en, plus an untouched sibling menu.
// PLAYWRIGHT_DIR=<installation> PW_CHROME=<Chrome> node mouse-menu.mjs <sim URL> <evidence dir> [--assert]
import fs from 'node:fs';
import assert from 'node:assert/strict';
import { launch, session } from './editor-lib.mjs';
const [base = 'http://127.0.0.1:5790', out = '/tmp/mouse-menu-evidence', flag] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await launch();
const result = {};
for (const lang of ['vi', 'en']) {
  const s = await session(browser, base, { lang });
  for (const id of ['mouse', 'lock']) {
    await s.ed.locator(`button[data-menu="${id}"]`).click();
    await s.settle();
    const boxes = await s.frame().evaluate(() => Array.from(document.querySelectorAll('.ea-menu [role=menuitem]')).map((b) => { const r = b.getBoundingClientRect(); return { t: b.textContent.trim(), x: Math.round(r.left), y: Math.round(r.top), w: Math.round(r.width) }; }));
    result[`${lang}-${id}`] = boxes;
    const fr = await s.frame().frameElement(), off = await fr.boundingBox(), m = await s.frame().evaluate(() => { const r = document.querySelector('.ea-menu').getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height }; });
    await s.page.screenshot({ path: `${out}/${lang}-${id}-menu.png`, clip: { x: off.x + m.x - 40, y: off.y + m.y - 50, width: m.w + 80, height: m.h + 60 } });
    await s.page.keyboard.press('Escape');
    await s.settle();
  }
  result[`${lang}-errors`] = s.errors;
  await s.closePage();
}
await browser.close();
fs.writeFileSync(`${out}/mouse-menu.json`, JSON.stringify(result, null, 1));
if (flag === '--assert') {
  for (const lang of ['vi', 'en']) {
    const b = result[`${lang}-mouse`];
    assert.equal(b.length, 11);
    assert.equal(b[0].w, Math.max(...b.map((i) => i.w)), 'Move spans the full width');
    const left = b[1].x;
    const right = b.find((i, k) => k > 0 && i.x > left).x;
    for (let k = 1; k < 11; k++) assert.equal(b[k].x, k % 2 ? left : right, `${lang} item ${k} column`);
    for (let k = 1; k < 11; k += 2) assert.equal(b[k].y, b[k + 1].y, `${lang} pair ${k} shares a row`);
    assert.ok(b[3].y > b[1].y && b[10].y > b[8].y);
    assert.deepEqual(result[`${lang}-errors`], []);
  }
  console.log('mouse-menu OK');
}
