// Headless enable-switch behavior and minimum-width cost proof.
// PLAYWRIGHT_DIR=<package root> PW_CHROME=<optional executable> node sim/e2e/list-switch.mjs [--before]
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {fileURLToPath} from 'node:url';
import {execFileSync} from 'node:child_process';
import {RULES,cssViewport,dpiOf,workArea} from '../src/sizing.ts';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'../..');
const require=createRequire(path.join(process.env.PLAYWRIGHT_DIR,'package.json'));
const {chromium}=require('playwright');
const {createServer}=await import(createRequire(path.join(root,'package.json')).resolve('vite'));
const before=process.argv.includes('--before'),phase=before?'before-switch':'after-switch';
const baseline='5b4ebf4d00703bef59f0d5fce203438e5a429650';
const out=path.join(root,'sim/e2e/evidence/status-bar');
const server=await createServer({root,logLevel:'error',plugins:[{name:'pre-switch-baseline',enforce:'pre',load(id){
 const rel=path.relative(path.resolve(root,'..'),id.split('?')[0]);
 if(before&&['frontend/src/components/Scripts.svelte','frontend/src/app.css'].includes(rel))return execFileSync('git',['show',`${baseline}:${rel}`],{cwd:root,encoding:'utf8'});
}}],server:{host:'127.0.0.1',port:5795,strictPort:true}});
await server.listen();
const browser=await chromium.launch({headless:true,...(process.env.PW_CHROME?{executablePath:process.env.PW_CHROME}:{})});
const rows=[];
const settle=page=>page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
try {
 for(const scaling of [100,125,150]){
  const dpi=dpiOf(scaling),work=workArea(scaling),def=RULES.current.initial(dpi,work),[mw,mh]=RULES.current.minSize(dpi,work);
  for(const [size,w,h] of [['default',def.w,def.h],['minimum',mw,mh]]){
   const vp=cssViewport(w,h,dpi);
   const context=await browser.newContext({viewport:{width:vp.w,height:vp.h},deviceScaleFactor:scaling/100});
   await context.route(/\/src\/main\.ts(\?.*)?$/,async route=>{const res=await route.fetch();await route.fulfill({response:res,body:(await res.text()).replace('const store = new AppStore(client, role);','const store = window.__store = new AppStore(client, role);')});});
   const page=await context.newPage();await page.goto('http://127.0.0.1:5795/');
   await page.waitForFunction(()=>window.__store?.loaded);await page.locator('#boot').waitFor({state:'detached'});
   for(const lang of ['en','vi']){
    await page.evaluate(async lang=>{(await import('/src/i18n/index.ts')).i18n.set(lang);window.__store.unsaved={};document.activeElement?.blur();},lang);
    await page.mouse.move(0,0);
    assert.equal(await page.locator('.switch:focus-visible').count(),0);
    const enabledBefore=await page.evaluate(()=>window.__store.scripts.map(s=>[s.id,s.enabled]));
    for(const retry of [false,true]){
     if(retry)await page.evaluate(()=>{for(const sc of window.__store.scripts)window.__store.unsaved[sc.id]={code:'SAVE_FAILED'};});
     await settle(page);
     const metrics=await page.evaluate(()=>{
      const rect=e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height,right:r.right,bottom:r.bottom};};
      const tr=document.querySelector('.tr.row'),heading=document.querySelector('.enabled-heading');
      const control=tr.querySelector('[role=switch],input.cb'),main=document.querySelector('main');
      main.scrollTop=0;main.scrollLeft=0;
      const names=[...document.querySelectorAll('.tr.row .name')].map(e=>{
       const range=document.createRange();range.selectNodeContents(e);const b=rect(e),text=range.getBoundingClientRect(),hotkey=rect(e.nextElementSibling.querySelector('kbd')),hotkeyCell=rect(e.nextElementSibling);
       const retry=e.querySelector('.link'),r=retry?rect(retry):null;
       return {name:e.firstChild.textContent.trim(),grouped:e.classList.contains('tree'),box:b,textWidth:text.width,spill:Math.max(0,text.right-b.right),hotkey,
        retry:r,retryBeyondName:r?Math.max(0,r.right-b.right):0,retryHotkeyCellOverlap:r?Math.max(0,Math.min(r.right,hotkeyCell.right)-Math.max(r.x,hotkeyCell.x)):0,retryGapToMode:r?hotkeyCell.right-r.right:null,retryOverlap:r?Math.max(0,Math.min(r.right,hotkey.right)-Math.max(r.x,hotkey.x)):0};
      });
      return {tracks:getComputedStyle(tr).gridTemplateColumns,control:rect(control),heading:rect(heading),
       centerOffset:rect(heading).x+rect(heading).width/2-(rect(control).x+rect(control).width/2),
       names,main:{scrollWidth:main.scrollWidth,clientWidth:main.clientWidth}};
     });
     rows.push({phase,scaling,size,lang,retry,...metrics});
     if(scaling===100)await page.screenshot({path:path.join(out,`${phase}-${lang}-${size}-${retry?'retry':'list'}.png`)});
     if(!before){assert.ok(Math.abs(metrics.control.width-38)<0.5);assert.ok(Math.abs(metrics.control.height-22)<0.5);assert.ok(Math.abs(metrics.centerOffset)<0.5);}
    }
    await page.evaluate(()=>{window.__store.unsaved={};});
    if(!before){
     const sw=page.getByTestId('script-enable').first().getByRole('switch');
     const initial=await sw.getAttribute('aria-checked');
     const selected=await page.evaluate(()=>window.__store.selectedId);
     const boxes=await page.locator('.tr.row').evaluateAll(es=>es.map(e=>{const b=e.getBoundingClientRect();return [b.x,b.y,b.width,b.height];}));
     const calls=()=>page.evaluate(()=>window.__store.api.__backend?.calls??window.__mock?.calls??[]);
     const start=await calls();
     await sw.click();await settle(page);assert.notEqual(await sw.getAttribute('aria-checked'),initial);
     assert.equal(await page.evaluate(()=>window.__store.selectedId),selected);
     await sw.press('Space');await settle(page);assert.equal(await sw.getAttribute('aria-checked'),initial);
     assert.equal(await page.evaluate(()=>window.__store.selectedId),selected);
     const after=await page.locator('.tr.row').evaluateAll(es=>es.map(e=>{const b=e.getBoundingClientRect();return [b.x,b.y,b.width,b.height];}));
     const movement=Math.max(...boxes.flatMap((b,i)=>b.map((v,j)=>Math.abs(v-after[i][j]))));assert.ok(movement<0.5);
     const end=await calls();assert.equal(end.filter(c=>c.method==='scripts.setEnabled').length-start.filter(c=>c.method==='scripts.setEnabled').length,2);
     const firstRow=page.locator('.tr.row').first();await firstRow.locator('.name').click();assert.notEqual(await page.evaluate(()=>window.__store.selectedId),selected);
     const group=page.getByTestId('group-enable').first().getByRole('switch');const groupInitial=await group.getAttribute('aria-checked');
     await group.press('Space');await settle(page);assert.notEqual(await group.getAttribute('aria-checked'),groupInitial);
     await group.press('Space');await settle(page);assert.equal(await group.getAttribute('aria-checked'),groupInitial);
     assert.deepEqual(await page.evaluate(()=>window.__store.scripts.map(s=>[s.id,s.enabled])),enabledBefore);
     rows.push({phase,scaling,size,lang,behavior:{clickOnce:true,spaceOnce:true,selectionUnchanged:true,nameSelects:true,groupSpace:true,groupRestored:true,rowMovement:movement}});
     await page.evaluate(async()=>{await window.__store.loadScripts();window.__store.selectedId=null;});
    }
   }
   await context.close();
  }
 }
}finally{
 fs.writeFileSync(path.join(out,`${phase}-measurements.json`),JSON.stringify({environment:{browser:browser.version(),node:process.version,platform:process.platform},rows},null,2)+'\n');
 await browser.close();await server.close();
}
console.log(`${phase}: ${rows.length} geometry/behavior cases passed`);
