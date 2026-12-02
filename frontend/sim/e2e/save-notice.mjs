import { languageHarness } from './editor-i18n.mjs';
// Usage: PLAYWRIGHT_DIR=<dir with node_modules/playwright> node save-notice.mjs <simUrl> <shotsDir>
// Runs against the real editor in the simulator; exercises short name-validation and long disk-write failure reasons.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const [base, shots, lang = 'en'] = process.argv.slice(2);
const { text: L, expose, initialize } = languageHarness(lang);
fs.mkdirSync(shots, { recursive: true });
const browser = await chromium.launch({ headless: true, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) });
const results = [];
try {
  for (const scaling of [100, 125, 150]) {
    for (const mode of ['Toggle', 'Separate']) {
      for (const clamped of [false, true]) {
        for (const reason of ['short', 'long']) {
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
          await expose(page);
    await page.goto(`${base}/?v=current&s=${scaling}${clamped ? '&workw=1366&workh=400' : ''}`);
          await initialize(page);
    const main = page.frameLocator('iframe[data-role="main"]');
          await main.getByText('Defense buff', { exact: true }).click();
          await main.getByRole('button', { name: L('Edit'), exact: true }).click();
          const ed = page.frameLocator('iframe[data-role="editor"]');
          await ed.getByLabel(L(mode), { exact: true }).check();
          await ed.locator('#ed-name').fill(reason === 'short' ? '' : 'Defense buff edited');
          const editor = page.locator('.win[data-role="editor"]');
          await page.locator('.win[data-role="editor"][data-state="open"]').waitFor();
          const before = await editor.boundingBox();
          const footerBefore = await ed.locator('.editor-foot').boundingBox();
          const cardsBefore = await ed.locator('.ea-body').evaluate(e => [...e.children, document.querySelector('.ea-foot')].map(c => c.getBoundingClientRect().toJSON()));
          const closeBefore = await ed.getByRole('button', { name: L('Close'), exact: true }).boundingBox();
          await ed.getByRole('button', { name: L('Close'), exact: true }).click();
          await ed.getByRole('alertdialog', { name: L('Unsaved Changes') }).waitFor();
          await ed.locator('.save-toast').waitFor();
          const frame = page.frames().find(frame => frame.url().includes('window=editor'));
          const geometry = async () => frame.evaluate(() => {
            const notice = document.querySelector('.save-toast');
            const rect = notice.getBoundingClientRect();
            const reason = notice.querySelector('.save-reason');
            const listRect = document.querySelector('.ea .list').getBoundingClientRect();
            const overlaps = [...document.querySelectorAll('button,input,a,select,textarea,[role=button],[tabindex]')].filter(button => {
              const b = button.getBoundingClientRect();
              const scrolledOut = button.closest('.list') && (b.bottom > listRect.bottom + .5 || b.top < listRect.top - .5);
              return !scrolledOut && !notice.contains(button) && b.width > 0 && b.height > 0 && rect.left < b.right && rect.right > b.left && rect.top < b.bottom && rect.bottom > b.top;
            }).map(button => button.getAttribute('aria-label') || button.id || button.textContent.trim());
            return {
              overlaps, rect: rect.toJSON(), title: notice.title, text: reason.textContent,
              ellipsizes: getComputedStyle(reason).textOverflow === 'ellipsis' && getComputedStyle(reason).whiteSpace === 'nowrap',
              viewport: { width: innerWidth, height: innerHeight },
              header: document.querySelector('.ea-foot').getBoundingClientRect().toJSON(),
              occupiedHeader: [...document.querySelectorAll('.ea-foot .indicator,.ea-foot [data-testid=editor-raw-json],.ea-foot .primary')].map(el => {
                const range = document.createRange();
                range.selectNodeContents(el);
                return { text: el.textContent, rect: range.getBoundingClientRect().toJSON() };
              }),
            };
          });
          const withDialog = await geometry();
          assert.deepEqual(withDialog.overlaps, [], 'toast must not intersect any underlying button, input or link, including Close');
          assert.equal(withDialog.title, withDialog.text, 'tooltip contains full reason');
          assert.equal(withDialog.ellipsizes, true);
          assert.ok(withDialog.rect.left >= 0 && withDialog.rect.right <= withDialog.viewport.width && withDialog.rect.top >= 0 && withDialog.rect.bottom <= withDialog.viewport.height, 'toast stays inside editor');
          assert.ok(withDialog.rect.top >= withDialog.header.top && withDialog.rect.bottom <= withDialog.header.bottom, 'toast stays inside its footer slot');
          for (const { text, rect } of withDialog.occupiedHeader) {
                        assert.ok(!(withDialog.rect.left < rect.right && withDialog.rect.right > rect.left && withDialog.rect.top < rect.bottom && withDialog.rect.bottom > rect.top), `toast avoids footer controls: ${text}`);
          }
          assert.equal(await ed.locator('.dialog-body p').first().textContent(), withDialog.text, 'dialog has same reason');
          assert.deepEqual(await editor.boundingBox(), before, 'editor bounds unchanged');
          assert.deepEqual(await ed.locator('.editor-foot').boundingBox(), footerBefore, 'footer bounds unchanged');
          assert.deepEqual(await ed.getByRole('button', { name: L('Close'), exact: true }).boundingBox(), closeBefore, 'Close does not move');
          await page.screenshot({ path: path.join(shots, `save-toast-and-close-${mode}-${clamped ? "clamped" : "fhd"}-${reason}-${scaling}.png`) });
          await ed.getByRole('button', { name: L('Keep editing'), exact: true }).click();
          await ed.getByRole('alertdialog').waitFor({ state: 'hidden' });
          const alone = await geometry();
          assert.deepEqual(await ed.locator('.ea-body').evaluate(e => [...e.children, document.querySelector('.ea-foot')].map(c => c.getBoundingClientRect().toJSON())), cardsBefore, 'toast does not change zone bounds');
          assert.deepEqual(alone.overlaps, [], 'toast alone must not intersect any underlying button, input or link');
          await page.screenshot({ path: path.join(shots, `save-toast-${mode}-${clamped ? "clamped" : "fhd"}-${reason}-${scaling}.png`) });
          await ed.getByRole('button', { name: L('Dismiss save error') }).click();
          await ed.locator('.save-toast').waitFor({ state: 'hidden' });
          assert.deepEqual(await ed.locator('.editor-foot').boundingBox(), footerBefore, 'dismiss does not move footer');
          assert.deepEqual(await ed.getByRole('button', { name: L('Close'), exact: true }).boundingBox(), closeBefore, 'dismiss does not move Close');
          assert.deepEqual(errors, []);
          results.push({ scaling, mode, clamped, reason, cardsBefore, before, footerBefore, closeBefore, withDialog, alone });
          await page.close();
        }
      }
    }
  }
  fs.writeFileSync(path.join(shots, 'results.json'), JSON.stringify(results, null, 2));
  console.log('PASS: 24 Toggle/Separate FHD/clamped cases; short/long floating toasts avoid controls and footer text; editor/footer/Close bounds unchanged at 100%, 125% and 150%');
} finally {
  await browser.close();
}
