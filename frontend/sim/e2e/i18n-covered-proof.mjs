// Separate proof that the Settings occluders are the intentionally open ProcessPicker.
import fs from 'node:fs';
import path from 'node:path';
import {createRequire} from 'node:module';
const require=createRequire(path.join(process.env.PLAYWRIGHT_DIR,'package.json'));
const {chromium}=require('playwright');
const [base='http://127.0.0.1:5864',out='/tmp/t5a-covered-dismiss-proof.json']=process.argv.slice(2);
const browser=await chromium.launch({channel:'chrome'}),result=[];
try{
 for(const lang of ['en','vi']){
  const page=await browser.newPage({viewport:{width:984,height:921}});
  await page.route(/\/src\/main\.ts(\?.*)?$/,async route=>{const response=await route.fetch();await route.fulfill({response,body:(await response.text()).replace('const store = new AppStore(client, role);','const store = window.__store = new AppStore(client, role);')});});
  await page.goto(base);await page.waitForFunction(()=>window.__store?.loaded);
  await page.evaluate(async lang=>{(await import('/src/i18n/index.ts')).i18n.set(lang);window.__store.go({name:'settings'});},lang);
  await page.locator('[data-testid=pick-process]').click();await page.locator('.picker-row').first().waitFor();
  const measure=()=>page.evaluate(()=>[...document.querySelectorAll('.switch,[data-testid=capture-overlay_hotkey],.ov-style > .setting-row.sub > button')].map(e=>{const r=e.getBoundingClientRect(),top=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);return {target:e.getAttribute('aria-label')||e.textContent.trim(),coverer:top?.tagName+'.'+top?.className,covered:!!top&&!e.contains(top)&&!top.contains(e)};}));
  const open=await measure();await page.locator('[data-testid=pick-process]').click();await page.locator('.picker-pop').waitFor({state:'detached'});const closed=await measure();
  if(!open.some(x=>x.covered)||closed.some(x=>x.covered))throw new Error('Unexpected picker dismissal hit-test result');
  result.push({lang,open,closed});await page.close();
 }
 fs.writeFileSync(out,JSON.stringify(result,null,2)+'\n');console.log(JSON.stringify(result));
}finally{await browser.close();}
