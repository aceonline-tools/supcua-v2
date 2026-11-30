// Focused simulator regression: host replies retain ApiError fields and conflicts.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { languageHarness } from './editor-i18n.mjs';
const require=createRequire(path.join(process.env.PLAYWRIGHT_DIR,'package.json'));
const { chromium }=require('playwright');
const [base='http://127.0.0.1:5800',out='/tmp/editor-error-reply']=process.argv.slice(2);
const browser=await chromium.launch({channel:'chrome'});
const results=[];
try {
 for(const lang of ['en','vi']) {
  const page=await browser.newPage(); const h=languageHarness(lang);await h.expose(page);
  await page.route('**/src/api/mockHub.ts*',async route=>{
   const response=await route.fetch();const source=await response.text();
   await route.fulfill({response,body:source.replace('this.backend = new MockBackend(seed);','this.backend = new MockBackend(seed); window.__replyBackend=this.backend; window.__replyApiError=ApiError;')});
  });
  await page.goto(base);await h.initialize(page);
  const main=page.frameLocator('iframe[data-role=main]');
  const frame=await(await main.locator('body').elementHandle()).ownerFrame();
  const structured={code:'HOTKEY_CONFLICT',message:'diagnostic',field:'stop_hotkey',conflicts:[{scriptId:'other',name:'Other',field:'start_hotkey',hotkey:{modifiers:[],key:'up'}}]};
  await page.evaluate(body=>{const b=window.__replyBackend;const original=b.call.bind(b);b.call=(method,params)=>method==='clipboard.write'?Promise.reject(new window.__replyApiError(body)):original(method,params);},structured);
  const roundtrip=await frame.evaluate(async()=>{try{await window.__editorTestStore.api.call('clipboard.write',{text:'test'});}catch(e){return e.body;}});
  assert.deepEqual(roundtrip,structured);
  await page.evaluate(()=>{window.__replyBackend.call=()=>Promise.reject(new Error('plain diagnostic'));});
  const fallback=await frame.evaluate(async()=>{try{await window.__editorTestStore.api.call('clipboard.write',{text:'test'});}catch(e){return e.body;}});
  assert.deepEqual(fallback,{code:'INTERNAL',message:'plain diagnostic'});
  results.push({lang,structured:roundtrip,fallback});await page.close();
 }
 fs.mkdirSync(out,{recursive:true});fs.writeFileSync(path.join(out,'error-reply-results.json'),JSON.stringify(results,null,2));
 console.log('PASS en/vi: ApiError fields/conflicts round-trip; plain errors retain code/message fallback');
}finally{await browser.close();}
