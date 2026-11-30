// Usage: PLAYWRIGHT_DIR=<dir with node_modules/playwright> node save-notice.mjs <simUrl> <shotsDir>
// Runs against the real editor in the simulator; injects only a mock disk-write failure.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const [base, shots] = process.argv.slice(2);
fs.mkdirSync(shots, { recursive: true });
const browser = await chromium.launch({ headless: false, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) });
const results = [];
try {
  for (const scaling of [100, 150]) {
    const page = await browser.newPage({ viewport: { width: 1920, height: 1080 } });
    const errors = [];
    page.on('pageerror', error => errors.push(String(error)));
    await page.route('**/src/api/mockHub.ts*', async route => {
      const response = await route.fetch();
      const source = await response.text();
      const original = 'this.backend = new MockBackend(seed);';
      assert.ok(source.includes(original), 'mock disk failure injection point exists');
      await route.fulfill({ response, body: source.replace(original, original + " this.backend.failSaveFor.add('b1');") });
    });
    await page.goto(`${base}/?v=current&s=${scaling}`);
    const main = page.frameLocator('iframe[data-role="main"]');
    await main.getByText('Defense buff', { exact: true }).click();
    await main.getByRole('button', { name: 'Edit', exact: true }).click();
    const ed = page.frameLocator('iframe[data-role="editor"]');
    await ed.locator('#ed-name').fill('Defense buff edited');
    const editor = page.locator('.win[data-role="editor"]');
    await page.locator('.win[data-role="editor"][data-state="open"]').waitFor();
    const before = await editor.boundingBox();
    const footerBefore = await ed.locator('.editor-foot').boundingBox();
    const closeBefore = await ed.getByRole('button', { name: 'Close', exact: true }).boundingBox();
    await ed.getByRole('button', { name: 'Close', exact: true }).click();
    await ed.getByRole('alertdialog', { name: 'Unsaved Changes' }).waitFor();
    await ed.locator('.save-notice').waitFor();
    const frame = page.frames().find(frame => frame.url().includes('window=editor'));
    const geometry = async () => frame.evaluate(() => {
      const notice = document.querySelector('.save-notice');
      const rect = notice.getBoundingClientRect();
      const overlaps = [...document.querySelectorAll('button')].filter(button => {
        const b = button.getBoundingClientRect();
        return b.width > 0 && b.height > 0 && rect.left < b.right && rect.right > b.left && rect.top < b.bottom && rect.bottom > b.top;
      }).map(button => button.getAttribute('aria-label') || button.textContent.trim());
      return { overlaps, rect: rect.toJSON(), title: notice.title, text: notice.textContent, ellipsizes: getComputedStyle(notice).textOverflow === 'ellipsis' && getComputedStyle(notice).whiteSpace === 'nowrap' };
    });
    const withDialog = await geometry();
    assert.deepEqual(withDialog.overlaps, [], 'notice must not intersect any button, including Close, Unlock Mouse, Unlock Keyboard or dismiss');
    assert.equal(withDialog.title, withDialog.text, 'tooltip contains full reason');
    assert.equal(withDialog.ellipsizes, true);
    assert.equal(await ed.locator('.dialog-body p').first().textContent(), withDialog.text, 'dialog has same reason');
    assert.deepEqual(await editor.boundingBox(), before, 'editor bounds unchanged');
    assert.deepEqual(await ed.locator('.editor-foot').boundingBox(), footerBefore, 'footer bounds unchanged');
    assert.deepEqual(await ed.getByRole('button', { name: 'Close', exact: true }).boundingBox(), closeBefore, 'Close does not move');
    await page.screenshot({ path: path.join(shots, `save-notice-and-close-${scaling}.png`) });
    await ed.getByRole('button', { name: 'Keep editing', exact: true }).click();
    await ed.getByRole('alertdialog').waitFor({ state: 'hidden' });
    const alone = await geometry();
    assert.deepEqual(alone.overlaps, [], 'notice alone must not intersect any button');
    await page.screenshot({ path: path.join(shots, `save-notice-${scaling}.png`) });
    await ed.getByRole('button', { name: 'Dismiss save error' }).click();
    await ed.locator('.save-notice').waitFor({ state: 'hidden' });
    assert.deepEqual(await ed.locator('.editor-foot').boundingBox(), footerBefore, 'dismiss does not move footer');
    assert.deepEqual(await ed.getByRole('button', { name: 'Close', exact: true }).boundingBox(), closeBefore, 'dismiss does not move Close');
    assert.deepEqual(errors, []);
    results.push({ scaling, before, footerBefore, closeBefore, withDialog, alone });
    await page.close();
  }
  fs.writeFileSync(path.join(shots, 'results.json'), JSON.stringify(results, null, 2));
  console.log('PASS: notice does not overlap any button; editor/footer/Close bounds unchanged at 100% and 150%');
} finally {
  await browser.close();
}
