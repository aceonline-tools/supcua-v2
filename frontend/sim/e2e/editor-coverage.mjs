// Exercises production transport events and editor presentation in both languages.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { languageHarness } from './editor-i18n.mjs';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const [base = 'http://127.0.0.1:5800', out = '/tmp/editor-coverage'] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await chromium.launch({ headless: true, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) });
const results = [];
try {
 for (const lang of ['en','vi']) {
  const { text: L, expose, initialize } = languageHarness(lang);
  const page = await browser.newPage({ viewport: { width: 1920, height: 1080 } });
  const errors = []; page.on('pageerror', e => errors.push(String(e)));
  await expose(page);
  await page.route('**/src/api/mockHub.ts*', async route => {
   const response = await route.fetch(); const source = await response.text();
   await route.fulfill({ response, body: source.replace('this.backend = new MockBackend(seed);', 'this.backend = new MockBackend(seed); window.__coverageBackend = this.backend;') });
  });
  await page.goto(base); await initialize(page);
  const main = page.frameLocator('iframe[data-role=main]');
  await main.getByText('Defense buff', { exact: true }).click();
  await main.getByRole('button', { name: L('Edit'), exact: true }).click();
  await page.locator('.win[data-role=editor][data-state=open]').waitFor();
  const ed = page.frameLocator('iframe[data-role=editor]');
  const frame = page.frames().find(f => f.url().includes('window=editor'));
  // Navigation hotkey: inject the native capture event, save, close/reopen and read persistence.
  await ed.locator('[data-testid=editor-hotkey-toggle]').click();
  await frame.waitForFunction(()=>{const e=window.__editorTestStore.editor;return e.capturing==='toggle' && !e.capturePending() && e.curKind==='hotkey' && e.curId!==null;});
  const captureId=await frame.evaluate(()=>window.__editorTestStore.editor.curId);
  await page.evaluate(captureId => { const b=window.__coverageBackend; b.push('capture.hotkey', { capture_id:captureId, field:'toggle', hotkey:{modifiers:[],key:'up'}, display:'up' }); }, captureId);
  await ed.locator('.kc-val kbd').getByText('up', {exact:true}).waitFor();
  await ed.getByRole('button', { name:L('Close'), exact:true }).click();
  await page.locator('.win[data-role=editor]').waitFor({state:'detached'});
  await main.getByRole('button', { name:L('Edit'), exact:true }).click();
  await page.locator('.win[data-role=editor][data-state=open]').waitFor();
  const ef = page.frames().find(f => f.url().includes('window=editor'));
  assert.equal(await ed.getByLabel(L('Toggle hotkey'), {exact:true}).locator('kbd').textContent(),'up');
  // Event delivery while main is disabled: no Settings interaction. Check actual browser focus/selection.
  await ed.locator('#ed-name').fill('Draft Tiếng Việt'); await ed.locator('#ed-name').focus();
  await ed.locator('#ed-name').evaluate(e => e.setSelectionRange(6,11));
  const other = lang==='en'?'vi':'en';
  await page.evaluate(async language => {
   await window.__coverageBackend.call('settings.update',{patch:{language}});
   window.__coverageBackend.push('settings.changed',{fields:['language'],language});
  }, other);
  await ed.locator(`html[lang=${other}]`).waitFor();
  assert.deepEqual(await ef.evaluate(() => {const e=document.querySelector('#ed-name');return [e===document.activeElement,e.value,e.selectionStart,e.selectionEnd,window.__editorTestStore.editor.dirty];}),[true,'Draft Tiếng Việt',6,11,true]);
  await page.evaluate(async language => {await window.__coverageBackend.call('settings.update',{patch:{language}});window.__coverageBackend.push('settings.changed',{fields:['language'],language});}, lang);
  await ed.locator(`html[lang=${lang}]`).waitFor();
  // Fill a structured sample of every action and open every inline action editor.
  const types = await ef.evaluate(() => {
   const e=window.__editorTestStore.editor;
   e.script.actions=e.catalog.map(s=>({type:s.type,x:640,y:360,key:'a',ms:100,count:2,timeout_ms:500,use_found_position:true,then:[],else:[]}));
   e.script.actions.push({type:'loop_end'},{type:'loop',count:0},{type:'mouse_move',source:'found'});
   return e.script.actions.map(a=>a.type);
  });
  await ed.locator('.action-row').first().waitFor();
  await page.screenshot({path:path.join(out,`${lang}-all-actions.png`)});
  const dialogs=[];
  for(let i=0;i<types.length;i++) {
   const opened=await ef.evaluate(async i=>{const e=window.__editorTestStore.editor;e.selectAction(i);await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));return !!e.actionDialog;},i);
   if(!opened) continue;
   await ed.locator('.action-row.selected .ea-inline').waitFor();
   if(types[i]==='key_press') {
    await ed.getByLabel(L('Key sequence'),{exact:true}).fill('not-a-key');
    await ed.locator('.ea-note.bad').waitFor();
   }
   await page.screenshot({path:path.join(out,`${lang}-action-${types[i]}-${i}.png`)});
   dialogs.push(types[i]);
   await ed.locator('.action-row.selected .ea-inline input,.action-row.selected .ea-inline button').first().press('Escape');
  }
  await ed.getByRole('button',{name:L('Raw JSON'),exact:true}).click();
  await ed.getByLabel(L('Script JSON')).fill('invalid');
  await ed.getByRole('button',{name:L('Apply'),exact:true}).click();
  await ed.getByRole('alert').waitFor();
  await page.screenshot({path:path.join(out,`${lang}-raw-invalid.png`)});
  await ed.getByRole('button',{name:L('Cancel'),exact:true}).click();
  // Cross-mode matched-field conflict. Matched field must be Start, not the edited Toggle.
  await page.evaluate(()=>{const other=window.__coverageBackend.body('b2');other.hotkey_mode='separate';other.toggle_hotkey=null;other.start_hotkey={modifiers:[],key:'up'};other.stop_hotkey={modifiers:[],key:'home'};});
  await ef.evaluate(()=>window.__editorTestStore.editor.markDirty());
  await ed.getByRole('button',{name:L('Close'),exact:true}).click();
  await ed.getByRole('alertdialog').waitFor();
  assert.ok((await ed.locator('.dialog-body p').first().textContent()).includes(lang==='vi'?'chạy':'Start'));
  await page.screenshot({path:path.join(out,`${lang}-conflict-start-field.png`)});
  await ed.getByRole('button',{name:L('No'),exact:true}).click();
  await ed.getByRole('alertdialog').waitFor({state:'detached'});
  await page.evaluate(()=>{window.__coverageBackend.body('b2').start_hotkey=null;});
  // Disk failure: actual save guard and identical reason in toast / close dialog.
  await page.evaluate(()=>window.__coverageBackend.failSaveFor.add('b1'));
  await ef.evaluate(()=>window.__editorTestStore.editor.markDirty());
  await ed.getByRole('button',{name:L('Close'),exact:true}).click();
  await ed.getByRole('alertdialog').waitFor();
  assert.equal(await ed.locator('.save-reason').textContent(),await ed.locator('.dialog-body p').first().textContent());
  await page.screenshot({path:path.join(out,`${lang}-discard-save-failed.png`)});
  await ed.getByRole('button',{name:L('Discard changes'),exact:true}).click();
  await page.locator('.win[data-role=editor]').waitFor({state:'detached'});
  assert.deepEqual(errors,[]); results.push({lang,navigationSave:true,liveEventDraftFocusSelection:true,types,dialogs,matchedField:'start_hotkey',saveReasonsIdentical:true,errors});
  await page.close();
 }
 fs.writeFileSync(path.join(out,'coverage-results.json'),JSON.stringify(results,null,2));
 console.log('PASS bilingual editor action/dialog, navigation save, event-switch and failed-save coverage');
} finally {await browser.close();}
