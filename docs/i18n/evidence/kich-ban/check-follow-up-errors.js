const {chromium}=require('playwright');const fs=require('node:fs');const {execFileSync}=require('node:child_process');
(async()=>{
 const root=process.env.KICH_BAN_ROOT||process.cwd();const {createServer}=await import(root+'/frontend/node_modules/vite/dist/node/index.js');
 const server=await createServer({root:root+'/frontend',cacheDir:'/tmp/kichban-followup-vite',logLevel:'error',server:{host:'127.0.0.1',port:5899,strictPort:true,fs:{allow:[root]}}});await server.listen();
 const browser=await chromium.launch({headless:true,executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'});
 const old=JSON.parse(execFileSync('git',['show','5c01748:locale/catalog.json'],{cwd:root}));const next=JSON.parse(fs.readFileSync(root+'/locale/catalog.json'));
 const cases=[['error.save_failed',{code:'SAVE_FAILED'}],...['editorOpen','editorClose','editorReset'].map(field=>['error.internal.'+field,{code:'INTERNAL',field}])];const results=[];
 try{
 for(const scale of [100,125,150])for(const kind of ['default','minimum']){
  const viewport=kind==='minimum'?{width:624,height:381}:{width:984,height:{100:921,125:777,150:633}[scale]};
  const context=await browser.newContext({viewport,deviceScaleFactor:scale/100});
  await context.route(/\/src\/main\.ts(\?.*)?$/,async route=>{const response=await route.fetch();await route.fulfill({response,body:(await response.text()).replace('const store = new AppStore(client, role);','const store = window.__store = new AppStore(client, role);')});});
  const page=await context.newPage();await page.goto('http://127.0.0.1:5899/');await page.waitForFunction(()=>window.__store?.loaded===true);await page.locator('#boot').waitFor({state:'detached'});
  for(const [id,error] of cases){
   const pair={};for(const [label,catalog]of [['before',old],['after',next]]){
    await page.evaluate(async({id,value,error})=>{const {catalog}=await import('/src/i18n/catalog.ts');const {i18n}=await import('/src/i18n/index.ts');i18n.set('en');catalog[id].vi=value;window.__store.error=error;i18n.set('vi');},{id,value:catalog[id].vi,error});
    await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
    await page.evaluate(()=>{for(const e of [document.scrollingElement,...document.querySelectorAll('*')]){if(e){e.scrollTop=0;e.scrollLeft=0;}}});
    pair[label]=await page.evaluate(async()=>{const {scanLayout}=await import('/src/lib/layoutScan.ts');const e=document.querySelector('.notices');return {text:e.textContent.trim(),height:e.getBoundingClientRect().height,findings:scanLayout(window)};});
   }
   const growth=await page.evaluate(async({before,after})=>{const {newInVietnamese}=await import('/src/lib/layoutScan.ts');return newInVietnamese(before,after);},{before:pair.before.findings,after:pair.after.findings});
   const result={scale,kind,id,before:pair.before,after:pair.after,newOrWorsened:growth,heightGrowth:pair.after.height-pair.before.height};results.push(result);
  }
  await context.close();
 }
 }finally{await browser.close();await server.close();}
 const report={cases:results.length,newOrWorsened:results.reduce((n,x)=>n+x.newOrWorsened.length,0),results};fs.writeFileSync(root+'/docs/i18n/evidence/kich-ban/follow-up-errors.json',JSON.stringify(report,null,1)+'\n');console.log(JSON.stringify(results.map(x=>({scale:x.scale,kind:x.kind,id:x.id,heightGrowth:x.heightGrowth,newOrWorsened:x.newOrWorsened.length}))));
})();
