// Headless regression coverage for the two-column editor, including its scrolled HD form.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {languageHarness} from './editor-i18n.mjs';
const require=createRequire(path.join(process.env.PLAYWRIGHT_DIR,'package.json'));
const {chromium}=require('playwright');
const [base='http://127.0.0.1:5810',out='/tmp/editor-interactions']=process.argv.slice(2);
fs.mkdirSync(out,{recursive:true});
const browser=await chromium.launch({headless:true,...(process.env.PW_CHROME?{executablePath:process.env.PW_CHROME}:{})}),results=[];
try{
 for(const lang of ['en','vi'])for(const clamped of [false,true]){
  const h=languageHarness(lang),L=h.text,page=await browser.newPage({viewport:{width:1920,height:1080}}),errors=[];
  page.on('pageerror',e=>errors.push(String(e)));await h.expose(page);
  await page.route('**/src/api/mockHub.ts*',async route=>{const response=await route.fetch(),body=await response.text();await route.fulfill({response,body:body.replace('this.backend = new MockBackend(seed);','this.backend = new MockBackend(seed); window.__interactionBackend = this.backend;')});});
  await page.goto(`${base}/?s=${clamped?150:100}${clamped?'&workw=1366&workh=696':''}`);await h.initialize(page);
  const main=page.frameLocator('iframe[data-role=main]'),ed=page.frameLocator('iframe[data-role=editor]'),shell=page.locator('.win[data-role=editor]');
  async function open(){await main.getByText('Defense buff',{exact:true}).click();await main.getByRole('button',{name:L('Edit'),exact:true}).click();await page.locator('.win[data-role=editor][data-state=open]').waitFor();}
  const frame=()=>page.frames().find(f=>f.url().includes('window=editor'));
  const actions=()=>frame().evaluate(()=>JSON.parse(JSON.stringify(window.__editorTestStore.editor.script.actions)));
  async function rawActions(a){await ed.getByRole('button',{name:L('Raw JSON'),exact:true}).click();const input=ed.getByLabel(L('Script JSON')),sc=JSON.parse(await input.inputValue());sc.actions=a;await input.fill(JSON.stringify(sc));await ed.getByRole('button',{name:L('Apply'),exact:true}).click();await ed.getByRole('dialog').waitFor({state:'detached'});}
  await open();
  await frame().evaluate(()=>{const e=window.__editorTestStore.editor;e.builder.key='a';e.builder.delay=321;e.builder.loop=3;e.mouse={x:123,y:456};});
  await rawActions([]);
  const cases=[['Move',{type:'mouse_move',x:123,y:456}],['Left Click',{type:'mouse_left_click'}],['Right Click',{type:'mouse_right_click'}],['Left Double',{type:'mouse_left_double'}],['Right Double',{type:'mouse_right_double'}],['Left Down',{type:'mouse_left_down'}],['Right Down',{type:'mouse_right_down'}],['Left Up',{type:'mouse_left_up'}],['Right Up',{type:'mouse_right_up'}],['Store Pos',{type:'mouse_store_pos'}],['Move Stored',{type:'mouse_move_stored'}],['Press',{type:'key_press',key:'a'}],['Key Down',{type:'key_down',key:'a'}],['Key Up',{type:'key_up',key:'a'}],['Wait',{type:'delay',ms:321}],['Start Loop',{type:'loop',count:3}],['End Loop',{type:'loop_end'}],['Lock Mouse',{type:'lock_mouse'}],['Unlock Mouse',{type:'unlock_mouse'}],['Lock Keyboard',{type:'lock_keyboard'}],['Unlock Keyboard',{type:'unlock_keyboard'}]];
  for(const [label,expected]of cases){const before=(await actions()).length;await ed.locator('.add-col').getByRole('button',{name:L(label),exact:true}).click();await frame().waitForFunction(n=>window.__editorTestStore.editor.script.actions.length===n,before+1);assert.deepEqual((await actions()).at(-1),expected,label);}
  // Actual draft autosave/checkpoint, then save-on-close and persistence on reopen.
  await page.waitForFunction(()=>window.__interactionBackend.calls.some(c=>c.method==='editor.checkpoint'&&c.params.script.actions.length===21));
  await ed.getByRole('button',{name:L('Close'),exact:true}).click();await shell.waitFor({state:'detached'});await open();assert.equal((await actions()).length,21);
  // Distinct actions make drag order observable. Pointer events remain inside headless Chrome.
  await rawActions(Array.from({length:6},(_,i)=>({type:'delay',ms:100+i})));
  await ed.locator('.action-list .list').evaluate(e=>{e.scrollTop=0;});
  const grip=await ed.locator('.grip').first().boundingBox(),target=await ed.locator('.action-row').nth(2).boundingBox();
  await page.mouse.move(grip.x+grip.width/2,grip.y+grip.height/2);await page.mouse.down();await page.mouse.move(target.x+target.width/2,target.y+target.height-2,{steps:10});await ed.locator('.drop-line').waitFor();await page.mouse.up();
  await frame().waitForFunction(()=>window.__editorTestStore.editor.script.actions[2].ms===100);assert.deepEqual((await actions()).map(a=>a.ms),[101,102,100,103,104,105]);
  assert.equal(await ed.locator('.caret-line').getAttribute('data-index'),'3');
  const caret=await ed.locator('.caret-line').boundingBox(),next=await ed.locator('.action-row').nth(3).boundingBox();assert.ok(Math.abs(caret.y-next.y)<3,'caret not at insertion gap');
  await ed.getByLabel(L('Wait ms'),{exact:true}).fill('321');await ed.locator('.add-col').getByRole('button',{name:L('Wait'),exact:true}).click();assert.deepEqual((await actions()).map(a=>a.ms),[101,102,100,321,103,104,105]);assert.equal(await ed.locator('.caret-line').getAttribute('data-index'),'4');
  // Capture fields retain their height for empty, one key and long modifier displays.
  const capture=[];
  for(const hk of [null,{modifiers:[],key:'a'},{modifiers:['ctrl','shift','alt','win'],key:'f12'}]){
   await ed.getByRole('button',{name:L('Raw JSON'),exact:true}).click();const input=ed.getByLabel(L('Script JSON')),sc=JSON.parse(await input.inputValue());sc.toggle_hotkey=hk;await input.fill(JSON.stringify(sc));await ed.getByRole('button',{name:L('Apply'),exact:true}).click();await ed.getByRole('dialog').waitFor({state:'detached'});capture.push(await ed.getByLabel(L('Toggle hotkey'),{exact:true}).evaluate(e=>e.getBoundingClientRect().height));
  }
  assert.equal(new Set(capture).size,1);
  // Key sequence dialog keeps a stable field for 32 keys, then none.
  await rawActions([{type:'key_press',keys:Array.from({length:32},()=>({key:'a',mods:['ctrl','shift']})),key_delay_ms:50}]);
  await ed.locator('.action-row').first().dblclick();const preview=ed.getByLabel(L('Key sequence'),{exact:true}),heights=[];
  for(const count of [32,3,1,0]){while(await ed.locator('.chip').count()>count)await ed.locator('.chip button:last-child').last().click();heights.push(await preview.evaluate(e=>e.getBoundingClientRect().height));assert.ok(await preview.evaluate(e=>e.scrollWidth<=e.clientWidth));}
  assert.equal(new Set(heights).size,1);await ed.getByRole('button',{name:L('Cancel'),exact:true}).click();
  const enabled=ed.getByRole('switch',{name:L('Enabled:').replace(/:$/, ''),exact:true}),old=await enabled.getAttribute('aria-checked');await enabled.focus();await page.keyboard.press('Space');assert.notEqual(await enabled.getAttribute('aria-checked'),old);
  await page.waitForFunction(old=>window.__interactionBackend.calls.some(c=>c.method==='editor.checkpoint'&&String(c.params.script.enabled)!==old),old);
  await ed.getByRole('button',{name:L('Close'),exact:true}).click();await shell.waitFor({state:'detached'});await open();assert.notEqual(await enabled.getAttribute('aria-checked'),old);
  assert.deepEqual(errors,[]);results.push({lang,clamped,buttons:cases.map(([label,action])=>({label,action})),dragOrder:true,insertionCaret:true,checkpoint:true,closeReopen:true,enabledSpacePersisted:true,capture,sequenceHeights:heights,errors});await page.close();
 }
}finally{fs.writeFileSync(path.join(out,'interactions.json'),JSON.stringify(results,null,2));await browser.close();}
console.log('PASS: all 21 builder buttons, draft checkpoints, Close/reopen, drag order and caret, capture geometry, Enabled Space/persistence; en/vi natural and clamped');
