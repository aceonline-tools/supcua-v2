// Headless screenshots of the list-first editor in the simulator.
// PLAYWRIGHT_DIR=<installation> node editor-shots.mjs <sim URL> <shots dir>
import fs from 'node:fs';
import path from 'node:path';
import { launch, session, fixture5, fixture30 } from './editor-lib.mjs';
const [base = 'http://127.0.0.1:5741', out = '/tmp/editor-shots'] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await launch();
const shot = (s, name) => s.shell.screenshot({ path: path.join(out, name) });
try {
  for (const lang of ['vi', 'en']) {
    const s = await session(browser, base, { lang });
    await s.setActions(fixture30()); await shot(s, `${lang}-fhd100-30-actions.png`);
    if (lang === 'vi') {
      await s.ed.locator('.action-row').nth(3).click({ position: { x: 150, y: 14 } }); await s.settle();
      await shot(s, 'vi-hover-free-row-actions.png');
      await s.ed.locator('.action-row').first().click({ position: { x: 150, y: 14 } }); await s.settle();
      const num = s.ed.locator('.action-row.selected .ea-inline input[type=number]');
      await num.fill('7500'); await s.settle(); await shot(s, 'vi-editing-wait-for-image-7500.png');
      await s.ed.getByLabel(s.L('Separate'), { exact: true }).check(); await s.settle(); await shot(s, 'vi-separate-hotkeys.png');
      await s.ed.getByLabel(s.L('Toggle'), { exact: true }).check(); await s.settle();
      await s.ed.locator('.action-row').nth(3).click({ position: { x: 150, y: 14 } }); await s.settle();
      await s.ed.locator('.action-row.selected').getByRole('button', { name: s.L('Record'), exact: false }).first().click(); await s.settle();
      await shot(s, 'vi-key-press-recording.png');
      await s.page.keyboard.press('Escape'); await s.settle();
      await s.ed.locator('[data-menu=keyboard]').click(); await s.ed.getByRole('menuitem', { name: s.L('Key Down'), exact: true }).click(); await s.settle();
      await shot(s, 'vi-add-key-capture-pending.png');
      await s.page.keyboard.press('Escape'); await s.settle();
      await s.ed.locator('[data-menu=mouse]').click(); await s.settle(); await shot(s, 'vi-add-menu-mouse.png');
      await s.page.keyboard.press('Escape');
      await s.setActions(fixture5()); await shot(s, 'vi-fhd100-5-actions.png');
    }
    await s.setActions([{ type: 'key_press', keys: Array.from({ length: 32 }, () => ({ key: 'a', mods: ['ctrl', 'shift'] })), key_delay_ms: 50 }, ...fixture5()]);
    await s.ed.locator('.action-row').first().click({ position: { x: 150, y: 14 } }); await s.settle(); await s.frame().evaluate(() => new Promise((r) => setTimeout(r, 100)));
    await s.ed.locator('.ea-showall').click(); await s.settle(); await shot(s, `${lang}-footer-show-all.png`);
    await s.closePage();
  }
  const hd = await session(browser, base, { lang: 'en', scaling: 150, screen: [1366, 768] });
  await hd.setActions(fixture30());
  await hd.ed.getByLabel(hd.L('Separate'), { exact: true }).check(); await hd.settle();
  await hd.ed.locator('.action-row').nth(3).click({ position: { x: 150, y: 14 } }); await hd.settle();
  await shot(hd, 'en-hd150-hardest.png');
  await hd.closePage();
} finally { await browser.close(); }
console.log(fs.readdirSync(out).join('\n'));
