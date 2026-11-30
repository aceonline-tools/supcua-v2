// Companion to i18n-layout.mjs: ensure each C4 tight row exists in every scanned viewport/language.
// Run with PLAYWRIGHT_DIR, optional PW_CHROME, --base <app URL>, --out <JSON path>.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';
const root = fileURLToPath(new URL('../../../', import.meta.url));
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const catalog = JSON.parse(fs.readFileSync(path.join(root, 'locale/catalog.json'), 'utf8'));
const opt = name => { const i = process.argv.indexOf(name); return i < 0 ? undefined : process.argv[i + 1]; };
const base = opt('--base') ?? 'http://127.0.0.1:5804/';
const output = opt('--out') ?? path.join(root, 'docs/i18n/evidence/c4/tight-rows.json');
(async()=>{
 const browser = await chromium.launch(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {});
 const ids = Object.entries(catalog).filter(([id,e])=>id.startsWith('settings.') && e.tight && /Settings|Version row/.test(e.ctx||''));
 const results=[];
 for(const scale of [100,125,150]) {
  for(const [kind,height,width] of [['default',scale===100?921:scale===125?777:633,984],['minimum',381,624]]) {
   const ctx=await browser.newContext({viewport:{width,height},deviceScaleFactor:scale/100});const p=await ctx.newPage();
   await p.goto(base);await p.locator('[data-testid=nav-settings]').click();
   for(const lang of ['en','vi']) {
    if(lang==='vi')await p.locator('select').selectOption(lang);
    const text=await p.locator('body').textContent();
    const rows=ids.map(([id,e])=>({id,text:e[lang],present:text.includes(e[lang])}));
    if(rows.some(r=>!r.present))throw new Error(JSON.stringify(rows.filter(r=>!r.present)));
    results.push({scale,kind,width,height,lang,rows});
   }
   await ctx.close();
  }
 }
 fs.writeFileSync(output,JSON.stringify({ids:ids.map(x=>x[0]),results},null,1)+'\n');
 console.log(`${ids.length} tight rows present across ${results.length} viewport/language combinations`);
 await browser.close();
})();
