// Scoped main-window i18n/layout proof. PLAYWRIGHT_DIR=<skill dir> node sim/e2e/status-bar.mjs [--before]
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { RULES, cssViewport, dpiOf, workArea } from '../src/sizing.ts';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const { createServer } = await import(createRequire(path.join(root, 'package.json')).resolve('vite'));
const before = process.argv.includes('--before');
const phase = before ? 'before' : 'after';
const out = path.join(root, 'sim/e2e/evidence/status-bar');
fs.mkdirSync(out, { recursive: true });
const baseline = {name:'status-bar-baseline',enforce:'pre',load(id){
 const rel=path.relative(path.resolve(root,'..'),id.split('?')[0]);
 if(before && ['frontend/src/components/Scripts.svelte','frontend/src/app.css'].includes(rel))return execFileSync('git',['show',`1ee3284a619efb1dcd6107ea1da876426aff1451:${rel}`],{cwd:root,encoding:'utf8'});
}};
const server = await createServer({ root, plugins:[baseline], logLevel: 'error', server: { host: '127.0.0.1', port: 5793, strictPort: true } });
await server.listen();
const browser = await chromium.launch({ headless: true, ...(process.env.PW_CHROME ? {executablePath:process.env.PW_CHROME} : {}) });
const rows = [];
const settle = page => page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
try {
 for (const scaling of [100,125,150]) {
  const dpi = dpiOf(scaling), work = workArea(scaling), def = RULES.current.initial(dpi,work);
  const [mw,mh] = RULES.current.minSize(dpi,work);
  for (const [size,w,h] of [['default',def.w,def.h],['minimum',mw,mh]]) {
   const vp = cssViewport(w,h,dpi);
   const context = await browser.newContext({ viewport: {width:vp.w,height:vp.h}, deviceScaleFactor: scaling/100 });
   await context.route(/\/src\/main\.ts(\?.*)?$/, async route => {
    const res = await route.fetch();
    await route.fulfill({ response:res, body:(await res.text()).replace('const store = new AppStore(client, role);','const store = window.__store = new AppStore(client, role);') });
   });
   const page = await context.newPage();
   await page.goto('http://127.0.0.1:5793/');
   await page.waitForFunction(() => window.__store?.loaded);
   await page.locator('#boot').waitFor({state:'detached'});
   for (const lang of ['en','vi']) {
    await page.evaluate(async lang => { (await import('/src/i18n/index.ts')).i18n.set(lang); },lang);
    let unlocked;
    for (const locked of [false,true]) {
     await page.evaluate(locked => { window.__store.state = {...window.__store.state,mouse_locked:locked,keyboard_locked:locked}; },locked);
     await settle(page);
     const metrics = await page.evaluate(async () => {
      const main = document.querySelector('main'), status = document.querySelector('.status');
      main.scrollLeft=0;main.scrollTop=0;
      const rect = e => { const r=e.getBoundingClientRect(); return {x:r.x,y:r.y,width:r.width,height:r.height}; };
      const boxes = Object.fromEntries([...status.children].map((e,i)=>[i,rect(e)]));
      const r=status.getBoundingClientRect();
      const text = e => { const range=document.createRange();range.selectNodeContents(e);const b=range.getBoundingClientRect();return {text:e.textContent,width:b.width,height:b.height,x:b.x,y:b.y,right:b.right}; };
      const heading=document.querySelector('.th > span'), checkbox=document.querySelector('.row .cb');
      const icons=[...status.querySelectorAll('.lk-m .icon,.lk-k .icon')].map(rect);
      const locks=[...status.querySelectorAll('.lk-m,.lk-k')];
      const {scanLayout}=await import('/src/lib/layoutScan.ts');
      const findings=scanLayout(window);
      main.scrollLeft=0;main.scrollTop=0;
      return {main:{clientWidth:main.clientWidth,scrollWidth:main.scrollWidth},status:rect(status),boxes,
       statusOverflow:Math.max(0,...[...status.children].map(e=>e.getBoundingClientRect().right-r.right)),
       lockText:locks.map(text), states:locks.map(e=>({title:e.title,accessibleName:e.getAttribute('aria-label'),box:rect(e.querySelector('.lock-state')??e),text:text(e.querySelector('.lock-state')??e),overflowX:getComputedStyle(e.querySelector('.lock-state')??e).overflowX,textOverflow:getComputedStyle(e.querySelector('.lock-state')??e).textOverflow})), icons, iconCenterOffsets:icons.map((b,i)=>b.y+b.height/2-(locks[i].getBoundingClientRect().y+locks[i].getBoundingClientRect().height/2)),
       header:{box:rect(heading),text:text(heading),checkbox:rect(checkbox),centerOffset:heading.getBoundingClientRect().x+heading.getBoundingClientRect().width/2-(checkbox.getBoundingClientRect().x+checkbox.getBoundingClientRect().width/2),other:rect(document.querySelector('.th > span:nth-child(2)'))},
       rctrlChips:status.querySelectorAll('kbd.keycap').length,adminCount:status.querySelectorAll('[data-testid=admin-status]').length,
       statusFindings:findings.filter(v=>v.selector.includes('.lk-')||v.selector.includes('.st-text')||v.selector.includes('.hint')||v.selector.includes('.status')), allFindings:findings};
     });
     if(!locked)unlocked=metrics.boxes;
     const layoutShift = locked ? Math.max(...Object.keys(unlocked).flatMap(k=>['x','y','width','height'].map(axis=>Math.abs(unlocked[k][axis]-metrics.boxes[k][axis])))) : 0;
     rows.push({phase,scaling,size,viewport:vp,lang,locked,layoutShift,...metrics});
     if(scaling===100)await page.screenshot({path:path.join(out,`${phase}-${lang}-${size}-${locked?'locked':'unlocked'}.png`)});
     if(!before){
      assert.equal(metrics.rctrlChips,1);assert.equal(metrics.adminCount,1);assert.ok(Math.abs(metrics.statusOverflow)<0.5);
      assert.equal(metrics.main.scrollWidth,metrics.main.clientWidth);
      assert.equal(metrics.statusFindings.length,0,JSON.stringify(metrics.statusFindings));
      assert.ok(Math.abs(layoutShift)<0.5);assert.equal(metrics.icons.length,2);
      for(const offset of metrics.iconCenterOffsets)assert.ok(Math.abs(offset)<0.5);
      for(const icon of metrics.icons){assert.ok(Math.abs(icon.width-14)<0.5);assert.ok(Math.abs(icon.height-14)<0.5);}
      for(const state of metrics.states){assert.equal(state.title,state.accessibleName);assert.equal(state.overflowX,'hidden');assert.equal(state.textOverflow,'ellipsis');assert.ok(state.text.width<=state.box.width);}
      assert.ok(metrics.header.text.width<=metrics.header.box.width);
      assert.ok(Math.abs(metrics.header.centerOffset)<0.5);
      assert.ok(Math.abs(metrics.header.box.y-metrics.header.other.y)<0.5);
     }
    }
   }
   await context.close();
  }
 }
} finally {
 fs.writeFileSync(path.join(out,`${phase}-measurements.json`),JSON.stringify({environment:{browser:browser.version(),node:process.version,platform:process.platform},rows},null,2)+'\n');
 await browser.close();await server.close();
}
console.log(`${phase}: ${rows.length} main-window language/size/scaling/lock cases measured`);
