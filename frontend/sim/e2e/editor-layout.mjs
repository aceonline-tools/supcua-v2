// Headless production editor in the simulator; supported sizes, fit and permitted clamp.
// PLAYWRIGHT_DIR=<installation> node editor-layout.mjs <sim URL> <evidence dir> [en|vi]
import { languageHarness } from './editor-i18n.mjs';
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const [base='http://127.0.0.1:5810',out='/tmp/editor-layout',lang='en']=process.argv.slice(2);
const {text:L,expose,initialize}=languageHarness(lang);
fs.mkdirSync(out,{recursive:true});
// Run the native self-test selectors verbatim too, so layout changes cannot leave CI probes stale.
const nativeSource=fs.readFileSync(new URL('../../../ui/selftest_e1c_windows.go',import.meta.url),'utf8');
const nativeProbe=name=>{
 const declaration=nativeSource.split('const '+name+' = ')[1];assert.ok(declaration,'native probe missing '+name);
 return [...declaration.split('\n\n')[0].matchAll(/`([^`]*)`|(edCardSlackJS|edLayoutJS|edAddSlackJS)/g)].map(t=>t[1]??nativeProbe(t[2])).join('');
};
const nativeLayoutJS=nativeProbe('edLayoutJS'),nativeSlackJS=nativeProbe('edCardSlackJS');
const nativeIntrinsicJS=nativeProbe('edIntrinsicJS'),nativeMetricsJS=nativeProbe('edMetricsJS'),nativeReachJS=nativeProbe('edReachJS');
const browser=await chromium.launch({headless:true,...(process.env.PW_CHROME?{executablePath:process.env.PW_CHROME}:{})});
const evidence=[];
try {
 for(const [screen,width,height] of [['fhd',1920,1080],['hd',1366,768]]) for(const scaling of [100,125,150]){
  const work=[width,height-({100:48,125:60,150:72}[scaling])],clamped=screen==='hd'&&scaling!==100;
  const page=await browser.newPage({viewport:{width:1920,height:1080}}),errors=[];
  page.on('pageerror',e=>errors.push(String(e)));await expose(page);
  await page.goto(`${base}/?s=${scaling}&workw=${work[0]}&workh=${work[1]}`);await initialize(page);
  const main=page.frameLocator('iframe[data-role=main]'),ed=page.frameLocator('iframe[data-role=editor]'),shell=page.locator('.win[data-role=editor]');
  const frame=()=>page.frames().find(f=>f.url().includes('window=editor'));
  const settle=()=>frame().evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
  async function open(){await main.getByText('Defense buff',{exact:true}).click();await main.getByRole('button',{name:L('Edit'),exact:true}).click();await page.locator('.win[data-role=editor][data-state=open]').waitFor();}
  async function close(){await ed.getByRole('button',{name:L('Close'),exact:true}).click();await shell.waitFor({state:'detached'});}
  async function setActions(n){
   await ed.getByRole('button',{name:L('Raw JSON'),exact:true}).click();const input=ed.getByLabel(L('Script JSON')),script=JSON.parse(await input.inputValue());
   script.actions=Array.from({length:n},(_,i)=>({type:'delay',ms:100+i}));await input.fill(JSON.stringify(script));await ed.getByRole('button',{name:L('Apply'),exact:true}).click();await ed.getByRole('dialog').waitFor({state:'detached'});await settle();await ed.locator('.action-list .list').evaluate(e=>{e.scrollTop=0;});
  }
  const metrics=()=>frame().evaluate(()=>{
   const rect=e=>{const r=e.getBoundingClientRect();return {left:r.left,right:r.right,top:r.top,bottom:r.bottom,width:r.width,height:r.height};};
   const left=document.querySelector('.editor-left'),list=document.querySelector('.action-list .list'),lr=list.getBoundingClientRect(),visible=e=>e.getBoundingClientRect().height>0;
   const scrollports=[...document.querySelectorAll('#editor-root,#editor-root *')].filter(visible).filter(e=>{const s=getComputedStyle(e);return (/auto|scroll/.test(s.overflowY)&&e.scrollHeight>e.clientHeight+1)||(/auto|scroll/.test(s.overflowX)&&e.scrollWidth>e.clientWidth+1);}).map(e=>e===list?'actions':e===left?'left':e.className||e.tagName);
   return {viewport:[innerWidth,innerHeight],left:rect(left),leftScroll:[left.scrollHeight,left.clientHeight],subGaps:[...document.querySelectorAll('.add-column')].map(c=>document.querySelector('.add-col').getBoundingClientRect().bottom-Math.max(...[...c.querySelectorAll('button,input,.tight')].map(e=>e.getBoundingClientRect().bottom))),cards:[...document.querySelectorAll('.script-card,.add-col')].map(c=>({rect:rect(c),scroll:[c.scrollHeight,c.clientHeight],slack:c.getBoundingClientRect().bottom-Math.max(...[...c.querySelectorAll('input,button,.small')].filter(visible).map(e=>e.getBoundingClientRect().bottom))})),actions:rect(document.querySelector('.action-list')),tools:[...document.querySelectorAll('.action-tools button')].map(rect),list:{client:list.clientHeight,scroll:list.scrollHeight,top:list.scrollTop},rows:[...list.querySelectorAll('.action-row')].filter(e=>{const r=e.getBoundingClientRect();return r.top>=lr.top-.1&&r.bottom<=lr.bottom+.1}).length,doc:[document.documentElement.scrollWidth,innerWidth,document.documentElement.scrollHeight,innerHeight],scrollports,buttonOverflow:[...document.querySelectorAll('#editor-root button:not(.hk-field)')].filter(visible).filter(e=>e.scrollWidth>e.clientWidth||[...e.querySelectorAll('.btn-label')].some(l=>l.scrollWidth>l.clientWidth)).map(e=>e.textContent.trim()),builderButtons:[...document.querySelectorAll('.add-col button')].map(e=>({group:e.closest('.mouse-column')?'mouse':'keyboard/wait/lock',label:(e.getAttribute('aria-label')||e.textContent).trim(),height:e.getBoundingClientRect().height})),captureHeights:[...document.querySelectorAll('.hk-field')].map(e=>e.getBoundingClientRect().height)};
  });
  function check(m,many){
   assert.ok(Math.abs(m.left.bottom-m.actions.bottom)<=1,'column bottoms differ');if(!clamped)assert.ok(Math.abs(m.cards[1].rect.bottom-m.actions.bottom)<=1,'left content ends above Actions');assert.equal(m.subGaps.length,2);assert.ok(m.subGaps.every(g=>g>=9&&g<=12),'Add sub-column gap '+JSON.stringify(m.subGaps));assert.ok(m.cards.every(c=>c.scroll[0]<=c.scroll[1]+1),'card scroll');assert.ok(m.cards.every(c=>c.slack>=9&&c.slack<=12),'card slack '+JSON.stringify(m.cards));
   assert.ok(m.doc[0]<=m.doc[1]&&m.doc[2]<=m.doc[3],'document overflow');assert.deepEqual(m.buttonOverflow,[],'truncated button labels');assert.equal(new Set(m.captureHeights).size,1,'capture heights differ');assert.ok(m.builderButtons.length>=21);const bh=m.builderButtons.map(b=>b.height);assert.ok(Math.max(...bh)-Math.min(...bh)<=1,'Add buttons differ in height '+JSON.stringify(m.builderButtons));
   assert.ok(m.tools.every(b=>Math.abs(b.top-m.tools[0].top)<=1&&b.left>=m.actions.left&&b.right<=m.actions.right&&b.bottom<=m.actions.bottom),'toolbar wraps/escapes');assert.equal(m.leftScroll[0]>m.leftScroll[1]+1,clamped,'wrong left clamp');assert.deepEqual(m.scrollports.sort(),[...(many?['actions']:[]),...(clamped?['left']:[])].sort(),'unexpected scrollport');
  }
  await open();
  const enabled=ed.getByRole('switch',{name:L('Enabled:').replace(/:$/, ''),exact:true});
  const enabledBefore=await enabled.getAttribute('aria-checked'),beforeSwitch=await metrics();
  const enabledText=ed.locator('label[for="ed-enabled"]');assert.equal(await enabled.getAttribute('aria-labelledby'),await enabledText.getAttribute('id'));
  await enabledText.click();assert.notEqual(await enabled.getAttribute('aria-checked'),enabledBefore,'visible Enabled label does not toggle');
  assert.equal((await metrics()).cards[0].rect.height,beforeSwitch.cards[0].rect.height);await enabledText.click();assert.equal(await enabled.getAttribute('aria-checked'),enabledBefore);
  await enabled.focus();await page.keyboard.press('Space');
  assert.notEqual(await enabled.getAttribute('aria-checked'),enabledBefore,'Space did not toggle Enabled');
  assert.equal((await metrics()).cards[0].rect.height,beforeSwitch.cards[0].rect.height,'Enabled moves Script card');
  assert.ok(await enabled.evaluate(e=>getComputedStyle(e).outlineStyle==='solid'&&parseFloat(getComputedStyle(e).outlineWidth)>0),'switch lacks focus ring');
  await page.keyboard.press('Space');assert.equal(await enabled.getAttribute('aria-checked'),enabledBefore);
  const titles=await frame().evaluate(()=>[...document.querySelectorAll('#editor-root h1,#editor-root h3')].map(h=>{const i=h.querySelector('svg'),s=h.querySelector('span'),a=i.getBoundingClientRect(),b=s.getBoundingClientRect();return {text:s.textContent,icon:i.dataset.icon,size:[a.width,a.height],gap:b.left-a.right,offset:Math.abs((a.top+a.bottom-b.top-b.bottom)/2),hidden:i.getAttribute('aria-hidden'),colour:getComputedStyle(i).color===getComputedStyle(h).color};}));
  assert.equal(titles.length,8);assert.ok(titles.every(t=>t.size.every(v=>v===14)&&t.gap===6&&t.offset<.5&&t.hidden==='true'&&t.colour),JSON.stringify(titles));
  assert.equal(await shell.locator('[data-edge]').count(),0);await setActions(5);await close();await open();await settle();
  const outer=await shell.getAttribute('data-outer'),[ow,oh]=outer.split('x').map(Number);assert.ok(ow<=work[0]&&oh<=work[1],'window exceeds work area');
  const few=await metrics();check(few,false);await shell.screenshot({path:path.join(out,`${lang}-${screen}-${scaling}-5.png`)});
  await setActions(36);const many=await metrics();check(many,true);const nativeLayout=await frame().evaluate(nativeLayoutJS),nativeSlack=await frame().evaluate(nativeSlackJS);assert.ok(nativeLayout.equal&&nativeLayout.singleRow,JSON.stringify(nativeLayout));assert.equal(nativeSlack.length,3);assert.ok(nativeSlack.every(g=>g>=9&&g<=12),JSON.stringify(nativeSlack));
  const nativeIntrinsic=await frame().evaluate(nativeIntrinsicJS),nativeMetrics=await frame().evaluate(nativeMetricsJS),nativeReach=await frame().evaluate(nativeReachJS);
  assert.ok(nativeMetrics.layout.equal&&nativeMetrics.layout.singleRow,JSON.stringify(nativeMetrics.layout));assert.equal(nativeMetrics.addGaps.length,2);assert.ok(nativeMetrics.addGaps.every(g=>g>=9&&g<=12));
  for(const gaps of [nativeIntrinsic.blank,nativeMetrics.blank]){assert.equal(gaps.length,3);assert.ok(gaps.every(g=>g>=9&&g<=12),JSON.stringify(gaps));}
  assert.ok(nativeReach.checked>0&&nativeReach.unreachable.length===0,JSON.stringify(nativeReach));assert.equal(nativeReach.ports.length,2);
  assert.deepEqual(many.viewport,few.viewport);await shell.screenshot({path:path.join(out,`${lang}-${screen}-${scaling}-36.png`)});
  const reach=await frame().evaluate(()=>{const p=document.querySelector('.editor-left');return [...p.querySelectorAll('button,input')].filter(e=>e.getBoundingClientRect().height).map(e=>{e.scrollIntoView({block:'nearest',inline:'nearest'});const a=p.getBoundingClientRect(),b=e.getBoundingClientRect();return {label:(e.getAttribute('aria-label')||e.id||e.textContent).trim(),reachable:b.top>=a.top-1&&b.bottom<=a.bottom+1&&b.left>=a.left-1&&b.right<=a.right+1};});});
  assert.ok(reach.every(c=>c.reachable),JSON.stringify(reach));
  if(clamped)await shell.screenshot({path:path.join(out,`${lang}-${screen}-${scaling}-36-left-bottom.png`)});
  const tab=[];
  if(clamped){
   await ed.locator('#ed-name').focus();const count=await ed.locator('.editor-left input,.editor-left button').count();
   for(let i=0;i<count+4;i++){const current=await frame().evaluate(()=>{const e=document.activeElement,p=document.querySelector('.editor-left');if(!p.contains(e))return null;const a=p.getBoundingClientRect(),b=e.getBoundingClientRect();return {label:(e.getAttribute('aria-label')||e.id||e.textContent).trim(),reachable:b.top>=a.top-1&&b.bottom<=a.bottom+1&&b.left>=a.left-1&&b.right<=a.right+1};});if(current)tab.push(current);await page.keyboard.press('Tab');}
   assert.ok(tab.length>15&&tab.every(c=>c.reachable),'Tab reachability '+JSON.stringify(tab));assert.ok(tab.some(c=>c.label===L('Unlock Keyboard')),'Tab never reached last builder button '+JSON.stringify(tab));
  }
  await ed.getByLabel(L('Separate'),{exact:true}).check();await settle();await ed.locator('.editor-left').evaluate(e=>{e.scrollTop=0;});
  const separate=await metrics();check(separate,true);assert.equal(separate.cards[0].rect.height,few.cards[0].rect.height,'Separate changes Script height');assert.equal(await shell.getAttribute('data-outer'),outer);await close();await open();
  assert.equal(await shell.getAttribute('data-outer'),outer,'fresh Separate/36 measurement changes size');assert.deepEqual(errors,[]);
  await close();await main.getByRole('button',{name:L('New'),exact:true}).click();await page.locator('.win[data-role=editor][data-state=open]').waitFor();
  assert.equal(await shell.getAttribute('data-outer'),outer,'New Script changes content size');
  assert.equal((await metrics()).cards[0].rect.height,few.cards[0].rect.height,'New Script changes settings height');
  evidence.push({lang,screen,scaling,work,outer,clamped,few,many,separate,reach,tab,titles,enabledBefore,nativeLayout,nativeSlack,nativeIntrinsic,nativeMetrics,nativeReach,errors});await page.close();
 }
} finally {fs.writeFileSync(path.join(out,`layout-results-${lang}.json`),JSON.stringify(evidence,null,2));await browser.close();}
console.log(JSON.stringify(evidence.map(({lang,screen,scaling,outer,many,clamped})=>({lang,screen,scaling,outer,rows:many.rows,clamped,scrollports:many.scrollports}))));
