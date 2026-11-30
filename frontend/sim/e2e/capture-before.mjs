// Capture the base revision's global field styles, using real Raw JSON updates for the three states.
// git show <base>:frontend/src/app.css > <baseline CSS>; PLAYWRIGHT_DIR=... node capture-before.mjs <URL> <baseline CSS> <out>
import fs from 'node:fs';
import path from 'node:path';
import {createRequire} from 'node:module';
const require=createRequire(path.join(process.env.PLAYWRIGHT_DIR,'package.json'));
const {chromium}=require('playwright');
const [base,css,out]=process.argv.slice(2);
const browser=await chromium.launch({channel:'chrome'});
try{
 const page=await browser.newPage({viewport:{width:1920,height:1200}});
 await page.goto(base);
 const m=page.frameLocator('iframe[data-role=main]');
 await m.getByText('Defense buff',{exact:true}).click();
 await m.getByRole('button',{name:'Edit',exact:true}).click();
 await page.locator('.win[data-role=editor][data-state=open]').waitFor();
 const ed=page.frameLocator('iframe[data-role=editor]');
 const f=page.frames().find(f=>f.url().includes('window=editor'));
 const heights=[];
 for(const [name,hk] of [['empty',null],['one',{modifiers:[],key:'a'}],['several',{modifiers:['ctrl','shift'],key:'a'}]]){
  await ed.getByRole('button',{name:'Raw JSON',exact:true}).click();
  const input=ed.getByLabel('Script JSON');const script=JSON.parse(await input.inputValue());script.toggle_hotkey=hk;
  await input.fill(JSON.stringify(script));await ed.getByRole('button',{name:'Apply',exact:true}).click();await ed.getByRole('dialog').waitFor({state:'detached'});
  await f.evaluate(text=>{const style=[...document.querySelectorAll('style')].find(e=>e.dataset.viteDevId?.endsWith('/src/app.css'));style.textContent=text;},fs.readFileSync(css,'utf8'));
  heights.push(await ed.getByLabel('Toggle hotkey',{exact:true}).evaluate(e=>e.getBoundingClientRect().height));
  await ed.locator('.hk').screenshot({path:path.join(out,`before-${name}.png`)});
 }
 fs.writeFileSync(path.join(out,'before-heights.json'),JSON.stringify({base:'ac0e496565f3e5ad41113a2f38bc7a1e188f5751',heights,method:'base global CSS applied to unchanged HotkeyInput markup; values set through Raw JSON'},null,2));
}finally{await browser.close()}
