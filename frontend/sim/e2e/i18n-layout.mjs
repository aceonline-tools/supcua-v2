// i18n overflow/clipping matrix (contract 7.3): main, Settings, and editor.
//   PLAYWRIGHT_DIR=<dir with node_modules/playwright> node sim/e2e/i18n-layout.mjs [--out <dir>] [--base <url>] [--sim <shellUrl> --shots <dir>]
// --settings limits surfaces to Settings; --scaling 100|125|150 and --window default|minimum select a viewport.
// Without --base it starts its own Vite dev server on the working tree (MockBackend, no host). The page's
// window.__store is exposed by rewriting the served main.ts in the browser only; nothing in src/ changes.
// For scaling 100/125/150 it uses the reduced logical viewport the real window gets (sim/src/sizing.ts: the default
// window and the minimum window, cssViewport) with deviceScaleFactor = scaling/100, scans every surface in en then
// live-switches to vi and reports the vi violations that en did not have. Exit 1 on any regression.
// --main: limit the audit to scripts surfaces (no Settings, editor, dialogs, or loader).
// --sim/--shots: also screenshots every surface in vi inside the FHD simulator shell (`SIM_TAGS=none npm run sim`).
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { RULES, cssViewport, dpiOf, workArea, EDITOR_MIN_CSS, editorBounds, editorFrame } from '../src/sizing.ts';
import { newInVietnamese } from '../../src/lib/layoutScan.ts';
import { auditVisible } from './i18n-visible.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const frontend = path.resolve(here, '../..');
const args = process.argv.slice(2);
const opt = (name) => { const i = args.indexOf(name); return i >= 0 ? args[i + 1] : undefined; };
const outDir = path.resolve(opt('--out') ?? path.join(frontend, '../docs/i18n/evidence/c3'));
const settingsOnly = args.includes('--settings');
const mainOnly = args.includes('--main');
const simUrl = opt('--sim');
const shotsDir = opt('--shots') ? path.resolve(opt('--shots')) : path.join(outDir, 'shots');
fs.mkdirSync(outDir, { recursive: true });

const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');

let server;
let base = opt('--base');
if (!base) {
  const frontendRequire = createRequire(path.join(frontend, 'package.json'));
  const { createServer } = await import(frontendRequire.resolve('vite'));
  server = await createServer({ root: frontend, logLevel: 'error', server: { host: '127.0.0.1', port: 5790, strictPort: true, fs: { allow: [path.resolve(frontend, '..')] } } });
  await server.listen();
  base = 'http://127.0.0.1:5790';
}

const browser = await chromium.launch({ headless: true, ...(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : {}) });

// Expose the store in the page by editing the served entry module (browser-side only).
async function exposeStore(ctx) {
  await ctx.route(/\/src\/main\.ts(\?.*)?$/, async (route) => {
    const res = await route.fetch();
    const body = (await res.text()).replace(/const store = new AppStore\(client, role\);/, 'const store = window.__store = new AppStore(client, role);');
    await route.fulfill({ response: res, body });
  });
}

// Each surface: how to reach it from a clean scripts page (runs in the page; `s` is the AppStore).
let SURFACES = [
  { id: 'scripts', setup: '' },
  { id: 'scripts-selected', setup: "s.select(s.scripts.find((x) => x.name === 'Auto attack')?.id ?? s.scripts[0].id)" },
  { id: 'scripts-group-collapsed', setup: "s.toggleCollapsed(s.rows.find((r) => r.kind === 'group').group.name)" },
  { id: 'scripts-sidebar-collapsed', setup: 's.setSidebarCollapsed(true)' },
  { id: 'scripts-banners', setup: "s.error = { code: 'NAME_TAKEN' }; s.unsaved[s.scripts[0].id] = { code: 'SAVE_FAILED' }; s.unsaved[s.scripts[1].id] = { code: 'SAVE_FAILED' }" },
  { id: 'scripts-error-long', setup: "s.error = { code: 'INTERNAL', field: 'editor_recovered', params: { path: 'C:\\\\Users\\\\player\\\\AppData\\\\Local\\\\supcua\\\\recovered\\\\draft-2026-11-28.json' } }" },
  { id: 'scripts-empty', setup: 's.scripts = []' },
  { id: 'delete-dialog', setup: "s.select(s.scripts[0].id); s.requestDelete()" },
  { id: 'update-dialog', setup: "s.update = { tag: 'v1.0.29', applying: false, pct: 0, failed: null }" },
  { id: 'update-dialog-failed', setup: "s.update = { tag: 'v1.0.29', applying: false, pct: 0, failed: { code: 'UPDATE_STALE', fallback: 'A newer update was found. Check again.' } }" },
  { id: 'update-dialog-applying', setup: "s.update = { tag: 'v1.0.29', applying: true, pct: 42, failed: null }" },
  { id: 'licence', setup: "s.boot = { ...s.boot, mode: 'notLicensed' }" },
  { id: 'licence-copied', setup: "s.boot = { ...s.boot, mode: 'notLicensed' };", copied: true },
  { id: 'settings', setup: "s.go({ name: 'settings' })", info: 'Settings body is C4 (still English); only the sidebar chrome is C3' },
  { id: 'settings-sidebar-collapsed', setup: "s.go({ name: 'settings' }); s.setSidebarCollapsed(true)", info: 'Settings body is C4' },
];
const settingsSurfaces = [
  { id: 'settings', setup: "s.go({ name: 'settings' })" },
  { id: 'settings-sidebar-collapsed', setup: "s.go({ name: 'settings' }); s.setSidebarCollapsed(true)" },
  ...[
    ['checking', { phase: 'checking' }], ['up-to-date', { phase: 'up_to_date', current: 'v1.9.0' }],
    ['available', { phase: 'available', tag: '1.9.1' }], ['applying', { phase: 'applying', tag: '1.9.1', pct: 42 }],
    ...['offline', 'rate_limited', 'other', 'stale'].map(kind => [kind, { phase: 'error', kind }]),
  ].map(([id, state]) => ({ id: `settings-update-${id}`, setup: `s.go({ name: 'settings' }); s.updateCheck = ${JSON.stringify(state)}` })),
  ...[
    ['open', { rows: [{ exe: 'ACEonline.exe', title: 'ACE Online' }], truncated: false }],
    ['empty', { rows: [], truncated: false }], ['error', 'error'],
    ['incomplete', { rows: [], truncated: true }],
    ['partial', { rows: [{ exe: 'ACEonline.exe', title: 'ACE Online' }], truncated: true }],
    ['no-matches', { rows: [{ exe: 'ACEonline.exe', title: 'ACE Online' }], truncated: false }],
    ['loading', 'loading'], ['save-error', { rows: [{ exe: 'ACEonline.exe', title: 'ACE Online' }], truncated: false }],
  ].map(([id, response]) => ({ id: `settings-picker-${id}`, picker: true, setup: `
    s.go({ name: 'settings' });
    if (!s.api.__c4Call) s.api.__c4Call = s.api.call.bind(s.api);
    s.api.call = async (method, ...args) => {
      if (method === 'processes.list') {
        const response = ${JSON.stringify(response)};
        if (response === 'error') throw new Error('fixture');
        if (response === 'loading') return new Promise(() => {});
        return response;
      }
      if (method === 'autoactive.set' && ${JSON.stringify(id)} === 'save-error') throw new Error('fixture');
      return s.api.__c4Call(method, ...args);
    };
  `, filter: id === 'no-matches', saveError: id === 'save-error' })),
];
SURFACES = settingsOnly ? settingsSurfaces : [...SURFACES.filter(s => !s.id.startsWith('settings')), ...settingsSurfaces];
if (mainOnly) SURFACES = SURFACES.filter(s => s.id.startsWith('scripts'));
const RESET = "(s) => { if (s.api.__c4Call) s.api.call = s.api.__c4Call; document.querySelector('[data-testid=pick-process][aria-expanded=true]')?.click(); s.updateCheck = { phase: 'idle' }; s.boot = { ...s.boot, mode: 'main' }; s.go({ name: 'scripts' }); s.error = null; for (const k of Object.keys(s.unsaved)) delete s.unsaved[k]; s.update = null; if (s.pendingDelete) s.cancelDelete(); s.setSidebarCollapsed(false); for (const g of s.rows.filter((r) => r.kind === 'group' && r.collapsed)) s.toggleCollapsed(g.group.name); }";

const settle = (page) => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(r, 30)))));

async function openApp(ctx, url, vp) {
  const page = await ctx.newPage();
  await page.setViewportSize(vp);
  await page.goto(url);
  await page.waitForFunction(() => window.__store?.loaded === true, null, { timeout: 30000 });
  await page.waitForSelector('#boot', { state: 'detached', timeout: 10000 }).catch(() => {});
  await settle(page);
  return page;
}

// What layoutScan cannot see: text that wraps to more lines, blocks that change size, and a page that starts to scroll.
const metricsOf = (page) => page.evaluate(() => {
  const r = (q) => { const e = document.querySelector(q); if (!e) return null; const b = e.getBoundingClientRect(); return [Math.round(b.width), Math.round(b.height)]; };
  const lines = Array.from(document.querySelectorAll('button, h1, h2, strong, small, kbd, p, .muted, .badge-unsaved, .dialog-title, .dialog-body, label, .banner, .hint')).map((e, i) => {
    const cs = getComputedStyle(e);
    const lh = parseFloat(cs.lineHeight) || parseFloat(cs.fontSize) * 1.4;
    const h = e.getBoundingClientRect().height - parseFloat(cs.paddingTop) - parseFloat(cs.paddingBottom) - parseFloat(cs.borderTopWidth) - parseFloat(cs.borderBottomWidth);
    return [`${e.tagName.toLowerCase()}${typeof e.className === 'string' && e.className ? '.' + e.className.trim().split(/\s+/).slice(0, 2).join('.') : ''}#${i}`, Math.max(1, Math.round(h / lh)), e.textContent];
  });
  const root = document.scrollingElement;
  const mainEl = document.querySelector('main');
  return {
    blocks: { sidebar: r('.sidebar'), pageHead: r('.page-head'), status: r('.card.status'), toolbar: r('.toolbar'), tableFoot: r('.table-foot'), notices: r('.notices'), dialog: r('.dialog') },
    lines,
    scrolls: { page: root.scrollHeight > innerHeight + 1, main: mainEl ? mainEl.scrollHeight > mainEl.clientHeight + 1 : false },
  };
});

function compareMetrics(en, vi) {
  const out = [];
  for (const [k, a] of Object.entries(en.blocks)) {
    const b = vi.blocks[k];
    const sized = k === 'notices' || k === 'dialog' ? a && b && b[1] > a[1] : a && b && (a[0] !== b[0] || a[1] !== b[1]); // popups are content-sized: only a taller one counts
    if (sized) out.push({ kind: 'layout-jump', selector: k, detail: `en ${a[0]}x${a[1]} -> vi ${b[0]}x${b[1]}` });
    if (!!a !== !!b) out.push({ kind: 'layout-jump', selector: k, detail: 'present in one language only' });
  }
  if (en.lines.length !== vi.lines.length) {
    out.push({ kind: 'lines-length-mismatch', selector: 'text-blocks', detail: `en ${en.lines.length} blocks -> vi ${vi.lines.length}` });
  } else {
    en.lines.forEach(([key, n], i) => { if (vi.lines[i][1] > n) out.push({ kind: 'wrap', selector: key, detail: `en ${n} line(s) -> vi ${vi.lines[i][1]} (${vi.lines[i][2]})` }); });
  }
  for (const k of ['page', 'main']) if (!en.scrolls[k] && vi.scrolls[k]) out.push({ kind: 'scroll', selector: k, detail: 'scrolls in vi only' });
  return out;
}

async function runSurface(page, surface, lang) {
  await page.evaluate(`(async () => { const { i18n } = await import('/src/i18n/index.ts'); i18n.set(${JSON.stringify(lang)}); const s = window.__store; (${RESET})(s); await s.loadScripts(); })()`);
  await settle(page);
  if (surface.setup) await page.evaluate(`(() => { const s = window.__store; ${surface.setup}; })()`);
  await settle(page);
  if (surface.picker) { await page.locator('[data-testid=pick-process]').click(); await settle(page); if (surface.filter) await page.locator('[data-testid=filter-processes]').fill('unmatched'); if (surface.saveError) await page.locator('.picker-row').evaluate(e => e.click()); await settle(page); }
  await page.evaluate(() => { for (const e of [document.scrollingElement, ...document.querySelectorAll('*')]) { if (e && (e.scrollTop || e.scrollLeft)) { e.scrollTop = 0; e.scrollLeft = 0; } } });
  // a modal covers the page behind it by design: scan the page as the app treats it (inert), not as "covered"
  await page.evaluate(() => { for (const e of document.querySelectorAll('.shell, .notices')) { if (document.querySelector('.modal-back')) e.setAttribute('inert', ''); else e.removeAttribute('inert'); } });
  if (surface.copied) { await page.locator('.copy-btn').click(); await settle(page); }
  if (surface.id.startsWith('settings-update-')) await page.locator('.upd-ctl').scrollIntoViewIfNeeded();
  await page.screenshot({ path: path.join(outDir, `${page.viewportSize().width}x${page.viewportSize().height}-${surface.id}-${lang}.png`) });
  const metrics = await metricsOf(page);
  const violations = await page.evaluate(async (settings) => {
    const { scanLayout } = await import('/src/lib/layoutScan.ts');
    const initial = scanLayout(window).map(v => ({ ...v, scanTarget: 'initial' }));
    if (!settings) return initial;
    // Scan every row in its own scroll position. Filter to the row's descendants so
    // unrelated offscreen rows do not mask genuine inner-container clipping.
    const rows = [...document.querySelectorAll('.setting-row')];
    for (const [index, row] of rows.entries()) {
      row.scrollIntoView({ block: 'center', inline: 'nearest' });
      await new Promise(resolve => requestAnimationFrame(resolve));
      const all = [...document.querySelectorAll('*')];
      const indices = new Set(all.flatMap((el, i) => row.contains(el) ? [i] : []));
      const findings = scanLayout(window).filter(v => {
        const match = v.selector.match(/element-index=(\d+)/);
        return match && indices.has(Number(match[1]));
      });
      initial.push(...findings.map(v => ({ ...v, scanTarget: `setting-row-${index}` })));
    }
    return initial;
  }, surface.id.startsWith('settings'));
  await collectVisible(page,violations,{surface:surface.id,lang,scaling:currentScaling,window:currentWindow,viewport:`${page.viewportSize().width}x${page.viewportSize().height}`,family:'main'});
  return { violations, metrics };
}

// Editor preview uses the same production EditorApp and MockBackend as the simulator.
// Native behavior remains outside Chromium evidence; this deliberately tests the contract's
// actual measured/default and EDITOR_MIN_CSS client sizes, independent of the main window.
async function editorMatrix(ctx, vp, scaling, kind) {
  const page = await openApp(ctx, `${base}/?window=editor`, {width:1920,height:1080});
  await page.locator('#editor-root').waitFor();
  await page.waitForFunction(() => !window.__editorMetrics?.().measuring);
  const measured=await page.evaluate(()=>window.__mock.calls.filter(c=>c.method==='editor.measured').at(-1)?.params);
  if(!measured?.cssW||!measured?.cssH)throw new Error('No actual editor.measured fixture reply');
  const dpi=dpiOf(scaling),bounds=editorBounds(measured.cssW,measured.cssH,dpi,workArea(scaling),{cx:960,cy:540},null),frame=editorFrame(dpi);
  const editorViewport=kind==='minimum'?EDITOR_MIN_CSS:{w:Math.round((bounds.place.w-frame.w)*96/dpi),h:Math.round((bounds.place.h-frame.h)*96/dpi)};
  await page.setViewportSize({width:editorViewport.w,height:editorViewport.h});await settle(page);
  const catalog = await page.evaluate(() => window.__store.editor.catalog.map(({type,params})=>({type,editable:params.length>0})));
  const types = catalog.map(s=>s.type);
  console.log(`editor matrix ${scaling}% ${kind}: ${types.length} action types`);
  const surfaces = [
    {id:'editor-toggle'}, {id:'editor-separate', separate:true}, {id:'editor-counts-2-3digits',counts:true},
    ...catalog.filter(s=>s.editable).map(({type})=>({id:`action-dialog-${type}`,type})),
    {id:'raw-editor',raw:true}, {id:'conflict-dialog',conflict:true},
    {id:'discard-dialog',discard:true}, {id:'save-toast',toast:true},
  ];
  const result=[];
  for(const surface of surfaces) {
    const langs={};
    for(const lang of ['en','vi']) {
      await page.evaluate(async ({lang,surface})=>{
        const {i18n}=await import('/src/i18n/index.ts');i18n.set(lang);
        const e=window.__store.editor;
        document.querySelector('#editor-root')?.removeAttribute('inert');
        e.actionDialog=null;e.raw=null;e.conflicts=null;e.discardPrompt=null;e.saveError=null;e.selected=-1;
        e.script.hotkey_mode=surface.separate?'separate':'toggle';
        e.script.actions=[...e.catalog.map(s=>({type:s.type,x:640,y:360,key:'a',ms:100,count:2,timeout_ms:500,use_found_position:true,then:[],else:[]})),{type:'loop_end'},{type:'loop',count:0},{type:'mouse_move',source:'found'}];
        if(surface.counts){const a=e.script.actions.find(a=>a.type==='if_image');a.then=Array.from({length:12},()=>({type:'delay',ms:100}));a.else=Array.from({length:123},()=>({type:'delay',ms:100}));}
        // Production Go English, already matched by C5's literal proof; the mock omits
        // image descriptions and found-position source, and has a different loop label.
        const {describeEditorAction}=await import('/src/lib/format.ts');
        i18n.set('en');e.englishLabels=e.script.actions.map(describeEditorAction);i18n.set(lang);
        if(surface.type){const i=e.script.actions.findIndex(a=>a.type===surface.type);e.selectAction(i);}
        if(surface.raw) await e.openRaw();
        if(surface.conflict)e.conflicts=[{scriptId:'s2',field:'start',name:'Shield refresh',hotkey:{modifiers:['ctrl'],key:'a'}}];
        if(surface.discard){e.discardOpen=true;e.discardFailure=null;}
        if(surface.toast){const {ApiError}=await import('/src/api/client.ts');e.saveFailure={error:new ApiError({code:'SAVE_FAILED',message:'fixture'}),script:e.script};}
      },{lang,surface});
      await settle(page);
      await page.evaluate(()=>{for(const e of [document.scrollingElement,...document.querySelectorAll('*')]){e.scrollTop=0;e.scrollLeft=0;}if(document.querySelector('.modal-back'))document.querySelector('#editor-root').setAttribute('inert','');});
      const active=await page.evaluate(()=>document.querySelector('[role=dialog],[role=alertdialog]')?.getAttribute('aria-labelledby'));
      if(surface.raw||surface.conflict||surface.discard) {
        if(!active) throw new Error(`Missing driven dialog: ${surface.id}`);
      }
      const inlineOpen=await page.evaluate(()=>!!document.querySelector('.ea-inline'));
      if(surface.type && surface.type!=='loop_end' && !inlineOpen) throw new Error(`Missing inline editor: ${surface.id}`);
      const actionRows=await page.evaluate(()=>[...document.querySelectorAll('.action-row')].flatMap(row=>{
        const el=row.querySelector('.ea-cell > .ellip')||(row.querySelector('.ea-cell > .ea-ktype')&&row.querySelector('.ea-cell'));if(!el)return [];
        const i=Number(row.dataset.index),r=document.createRange();r.selectNodeContents(el);const text=r.getBoundingClientRect();
        return [{type:window.__store.editor.script.actions[i].type,text:el.textContent,textLeft:text.left,textRight:text.right,textWidth:text.width,viewportWidth:innerWidth}];
      }));
      if(actionRows.length!==types.length+3-(inlineOpen?1:0))throw new Error(`Missing action rows: ${surface.id}`);
      const violations=await page.evaluate(async()=>{
        const {scanLayout}=await import('/src/lib/layoutScan.ts');
        const targets=document.querySelector('.modal-back')?['.dialog-body','.dialog-footer']:['.action-row','.ea-toolbar button','.ea-menu button','.ea-head .input','.ea-head button','.ea-head .lbl','.ea-foot'];
        const out=[];
        const scan=(target,root)=>{
          const all=[...document.querySelectorAll('*')];
          const indices=root?new Set(all.flatMap((el,i)=>root.contains(el)?[i]:[])):null;
          const findings=scanLayout(window).filter(v=>{
            if(!indices)return true;
            const m=v.selector.match(/element-index=(\d+)/);return m&&indices.has(Number(m[1]));
          });
          out.push(...findings.map(v=>({...v,scanTarget:target})));
        };
        scan('initial');
        for(const selector of targets)for(const [i,e]of [...document.querySelectorAll(selector)].entries()) {
          e.scrollIntoView({block:'center'});await new Promise(requestAnimationFrame);scan(`${selector}:${i}`,e);
        }
        return out;
      });
      langs[lang]={violations,metrics:await metricsOf(page),actionRows};
      await collectVisible(page,violations,{surface:surface.id,lang,scaling,window:kind,viewport:`${editorViewport.w}x${editorViewport.h}`,family:'editor'});
      if(lang==='vi' && ['editor-separate','action-dialog-key_down','save-toast'].includes(surface.id)) {
        await page.screenshot({path:path.join(outDir,`${scaling}-${kind}-${surface.id}-vi.png`)});
      }
    }
    const newer=newInVietnamese(langs.en.violations,langs.vi.violations), changed=new Set(newer);
    for(const v of langs.vi.violations){v.classification=changed.has(v)?'vi regression: new or >1px worse':'English baseline, not worsened';v.classificationReason='Compared by scan target, kind, element, clipping ancestor and per-axis overflow magnitude (>1px).';}
    const regressions=[...newer,...compareMetrics(langs.en.metrics,langs.vi.metrics)];
    result.push({id:surface.id,editorSizing:{measured,bounds,client:editorViewport,minimumCellIndependence:'720x240 CSS at all three device scale factors'}, rowMeasurements:surface.id.startsWith('editor-')?{en:langs.en.actionRows,vi:langs.vi.actionRows}:undefined, actionCoverage:surface.id.startsWith('editor-')?catalog.map(s=>({...s,dialog:s.editable?'covered in action-dialog-'+s.type:'no dialog by design (frontend/src/lib/editor.svelte.ts:187-191)'})):undefined,enViolations:langs.en.violations,viViolations:langs.vi.violations,regressions});
  }
  await page.close();return result;
}

async function languageSwitchProof() {
  const ctx = await browser.newContext(); await exposeStore(ctx);
  const page = await openApp(ctx, `${base}/`, { width: 984, height: 921 });
  await page.evaluate(() => window.__store.go({ name: 'settings' }));
  await page.locator('select').selectOption('vi');
  await page.getByRole('heading', { name: 'Cài đặt', exact: true }).waitFor();
  const persisted = await page.evaluate(async () => (await window.__store.api.call('settings.get')).language);
  if (persisted !== 'vi') throw new Error('Language did not persist in mock');
  await page.evaluate(async () => { await window.__store.loadSettings(); });
  if (await page.locator('select').inputValue() !== 'vi') throw new Error('Language lost after settings reload');
  await ctx.close(); return { immediateText: true, persisted, settingsReload: true };
}
let currentScaling=100,currentWindow='default';
const visible={cases:[],artifacts:[],covered:[]};
async function collectVisible(page,findings,context){
  if(process.argv.includes('--no-visible'))return;
  const r=await auditVisible(page,findings,context,outDir);
  for(const k of ['cases','artifacts','covered'])visible[k].push(...r[k]);
  fs.writeFileSync(path.join(outDir,'visibility-audit.json'),JSON.stringify(visible,null,1)+'\n');
}
const switchProof = await languageSwitchProof();
const report = { generated: new Date().toISOString(), environment: { browser: browser.version(), node: process.version, platform: process.platform, arch: process.arch }, switchProof, rules: 'sim/src/sizing.ts: main RULES.current/cssViewport; editor actual editor.measured -> editorBounds/editorFrame; minimum EDITOR_MIN_CSS', combos: [], regressions: 0, viTotal: 0, enTotal: 0 };
const shotsFor = [];
// Negative proof: the scan must see an over-long Vietnamese string (otherwise "0 regressions" means nothing).
{
  const vp = cssViewport(RULES.current.initial(dpiOf(100), workArea(100)).w, RULES.current.initial(dpiOf(100), workArea(100)).h, dpiOf(100));
  const ctx = await browser.newContext({ viewport: { width: vp.w, height: vp.h } });
  await exposeStore(ctx);
  const page = await openApp(ctx, `${base}/`, { width: vp.w, height: vp.h });
  const surface = { id: 'sensitivity-proof-scripts', setup: '' };
  const en = await runSurface(page, surface, 'en');
  await page.evaluate(async () => { const { catalog } = await import('/src/i18n/catalog.ts'); catalog['main.cloneScript'].vi = 'Nhân bản kịch bản này thành một bản sao hoàn toàn mới'; catalog['main.globalActive'].vi = 'Bật hoặc tắt toàn bộ kịch bản trên toàn cục'; });
  const vi = await runSurface(page, surface, 'vi');
  const seen = new Set(en.violations.map((v) => `${v.kind}|${v.selector}`));
  report.sensitivityProof = vi.violations.filter((v) => !seen.has(`${v.kind}|${v.selector}`)).length + compareMetrics(en.metrics, vi.metrics).length;
  if (!report.sensitivityProof) { console.error('scan is insensitive: an over-long vi string was not detected'); report.regressions++; }
  await ctx.close();
}


for (const scaling of [100, 125, 150].filter(s => !opt('--scaling') || s === Number(opt('--scaling')))) {
  const dpi = dpiOf(scaling);
  const work = workArea(scaling);
  const def = RULES.current.initial(dpi, work);
  const [mw, mh] = RULES.current.minSize(dpi, work);
  for (const [kind, outer] of [['default', { w: def.w, h: def.h }], ['minimum', { w: mw, h: mh }]].filter(([kind]) => !opt('--window') || kind === opt('--window'))) {
    currentScaling=scaling;currentWindow=kind;
    const vp = cssViewport(outer.w, outer.h, dpi);
    const ctx = await browser.newContext({ viewport: { width: vp.w, height: vp.h }, deviceScaleFactor: scaling / 100 });
    await exposeStore(ctx);
    const page = await openApp(ctx, `${base}/`, { width: vp.w, height: vp.h }, scaling);
    const combo = { scaling, window: kind, outer: `${outer.w}x${outer.h}`, viewport: `${vp.w}x${vp.h}`, surfaces: [] };
    for (const surface of SURFACES) {
      const en = await runSurface(page, surface, 'en');
      const vi = await runSurface(page, surface, 'vi');
      const newer=newInVietnamese(en.violations,vi.violations), changed=new Set(newer);
      for(const v of vi.violations){v.classification=changed.has(v)?'vi regression: new or >1px worse':'English baseline, not worsened';v.classificationReason='Compared by scan target, kind, element, clipping ancestor and per-axis overflow magnitude (>1px).';}
      const regress=[...newer,...compareMetrics(en.metrics,vi.metrics)];
      report.enTotal += en.violations.length;
      report.viTotal += vi.violations.length;
      report.regressions += regress.length;
      combo.surfaces.push({ id: surface.id, info: surface.info, enViolations: en.violations, viViolations: vi.violations, regressions: regress, });
    }
    const editors = (mainOnly || settingsOnly) ? [] : await editorMatrix(ctx, vp, scaling, kind);
    for (const entry of editors) {
      report.enTotal += entry.enViolations.length;
      report.viTotal += entry.viViolations.length;
      report.regressions += entry.regressions.length;
      combo.surfaces.push(entry);
    }
    // live switch must not remount: the focused sidebar toggle keeps focus and the DOM node
    const kept = await page.evaluate(async () => {
      const { i18n } = await import('/src/i18n/index.ts');
      i18n.set('en');
      const el = document.querySelector('.side-toggle');
      el.focus();
      i18n.set('vi');
      await new Promise((r) => setTimeout(r, 50));
      return document.activeElement === el && el === document.querySelector('.side-toggle');
    });
    combo.liveSwitchKeepsFocusedNode = kept;
    if (!kept) report.regressions++;
    // loader first paint (lang-init.js) and states, real index.html
    await page.close();
    const loaderResults = [];
    const loaderScan = async (name, query, lang) => {
      const lp = await ctx.newPage();
      if (lang === 'vi') await lp.addInitScript(() => { window.__lang = 'vi'; });
      await lp.goto(`${base}/${query}`);
      await lp.waitForSelector(name === 'failed' ? '#boot.err #boot-go:not([hidden])' : '#boot', { timeout: 15000 });
      if (name === 'starting') await lp.waitForSelector('#boot[data-status=visible]', { timeout: 6000 }).catch(() => {});
      await settle(lp);
      const texts = await lp.evaluate(() => ({ st: document.getElementById('boot-st')?.textContent, go: document.getElementById('boot-go')?.textContent, lang: document.documentElement.lang }));
      const violations = await lp.evaluate(async () => (await import('/src/lib/layoutScan.ts')).scanLayout(window));
      await lp.screenshot({ path: path.join(outDir, `${scaling}-${kind}-loader-${name}-${lang}.png`) });
      await lp.close();
      return { texts, violations };
    };
    for (const [name, query] of (mainOnly ? [] : [['starting', '?loaderDelay=4000'], ['failed', '?loaderFail=settings.get']])) {
      const en = await loaderScan(name, query, 'en');
      const vi = await loaderScan(name, query, 'vi');
      const regressions=newInVietnamese(en.violations,vi.violations), changed=new Set(regressions);
      for(const v of vi.violations){v.classification=changed.has(v)?'vi regression: new or >1px worse':'English baseline, not worsened';v.classificationReason='Same scanner and magnitude-aware comparison.';}
      loaderResults.push({ state: name, texts: vi.texts, enTexts: en.texts, enViolations: en.violations, viViolations: vi.violations, regressions });
      report.enTotal += en.violations.length;
      report.viTotal += vi.violations.length;
      report.regressions += regressions.length;
    }
    combo.loader = loaderResults;
    await ctx.close();
    report.combos.push(combo);
    fs.writeFileSync(path.join(outDir, 'overflow-report.json'), JSON.stringify(report, null, 1) + '\n');
    console.log(`${scaling}% ${kind} ${vp.w}x${vp.h}: ${combo.surfaces.reduce((n, s) => n + s.regressions.length, 0)} vi regressions, ${combo.surfaces.reduce((n, s) => n + s.viViolations.length, 0)} vi / ${combo.surfaces.reduce((n, s) => n + s.enViolations.length, 0)} en violations, loader ${loaderResults.map((l) => `${l.state}=${l.texts.st}/${l.texts.go}`).join(' ')}`);
  }
}

fs.writeFileSync(path.join(outDir, 'overflow-report.json'), JSON.stringify(report, null, 1) + '\n');

if (simUrl) {
  fs.mkdirSync(shotsDir, { recursive: true });
  for (const scaling of [100, 125, 150].filter(s => !opt('--scaling') || s === Number(opt('--scaling')))) {
    const ctx = await browser.newContext({ viewport: { width: 1920, height: 1080 } });
    await exposeStore(ctx);
    const page = await ctx.newPage();
    await page.goto(`${simUrl}/?v=current&s=${scaling}`);
    const frame = page.frameLocator('iframe[data-role="main"]');
    await frame.locator('.page-head').waitFor({ timeout: 30000 });
    const fr = page.frames().find((f) => f.parentFrame() === page.mainFrame() && f.url().includes('role=main')) ?? page.frames().find((f) => f.parentFrame() === page.mainFrame());
    await fr.waitForFunction(() => window.__store?.loaded === true, null, { timeout: 30000 });
    for (const surface of SURFACES.filter((s) => !s.info)) {
      await fr.evaluate(`(async () => { const { i18n } = await import('/src/i18n/index.ts'); i18n.set('vi'); const s = window.__store; (${RESET})(s); await s.loadScripts(); })()`);
      if (surface.setup) await fr.evaluate(`(() => { const s = window.__store; ${surface.setup}; })()`);
      if (surface.picker) { await frame.locator('[data-testid=pick-process]').click(); if (surface.filter) await frame.locator('[data-testid=filter-processes]').fill('unmatched'); if (surface.saveError) await frame.locator('.picker-row').evaluate(e => e.click()); }
      if (surface.copied) await frame.locator('.copy-btn').click();
      await page.waitForTimeout(250);
      if (surface.id.startsWith('settings-update-')) await frame.locator('.upd-ctl').scrollIntoViewIfNeeded();
      const file = path.join(shotsDir, `vi-${scaling}-${surface.id}.png`);
      await page.screenshot({ path: file });
      shotsFor.push(path.relative(outDir, file));
      if (surface.id === 'settings') {
        for (const [section, selector] of [['style', '[data-testid=overlay-style]'], ['configuration', '[data-testid=capture-global_hotkey]'], ['license', '.upd-ctl']]) {
          await frame.locator(selector).scrollIntoViewIfNeeded();
          const sectionFile = path.join(shotsDir, `vi-${scaling}-settings-${section}.png`);
          await page.screenshot({ path: sectionFile }); shotsFor.push(path.relative(outDir, sectionFile));
        }
      }
    }
    await ctx.addInitScript(() => { window.__lang = 'vi'; });
    const appUrl = fr.url();
    for (const [name, knob] of [['starting', 'loaderDelay=4000'], ['failed', 'loaderFail=settings.get']]) {
      await fr.goto(`${appUrl}&${knob}`);
      await frame.locator(name === 'failed' ? '#boot.err #boot-go:not([hidden])' : '#boot').waitFor();
      const file = path.join(shotsDir, `vi-${scaling}-loader-${name}.png`);
      await page.screenshot({ path: file });
      shotsFor.push(path.relative(outDir, file));
    }
    await ctx.close();
  }
  report.screenshots = shotsFor;
}

await browser.close();
if (server) await server.close();

fs.writeFileSync(path.join(outDir, 'overflow-report.json'), JSON.stringify(report, null, 1) + '\n');
const lines = [
  '# i18n overflow report (contract 7.3)', '',
  `Generated ${report.generated}. Viewports: main RULES.current/cssViewport; editor editor.measured -> editorBounds/editorFrame and EDITOR_MIN_CSS. Main minimum 624x381 and editor minimum 720x240 repeat at DPR 1/1.25/1.5; they are not independent layout widths. Baseline = the same surface in en; a vi finding counts if new or its per-axis overflow grows by more than 1px.`, '',
  `en violations: ${report.enTotal}, vi violations: ${report.viTotal}, **vi regressions: ${report.regressions}**. Negative proof: an over-long vi string is detected as ${report.sensitivityProof} new violation(s).`, '',
  '| scaling | window | main outer | main CSS | editor CSS | surfaces | en viol. | vi viol. | vi regressions | live switch keeps node |', '|---|---|---|---|---|---|---|---|---|---|',
  ...report.combos.map((c) => `| ${c.scaling}% | ${c.window} | ${c.outer} | ${c.viewport} | ${Object.values(c.surfaces.find(s=>s.editorSizing)?.editorSizing.client ?? {}).join('x')} | ${c.surfaces.length} | ${c.surfaces.reduce((n, s) => n + s.enViolations.length, 0)} | ${c.surfaces.reduce((n, s) => n + s.viViolations.length, 0)} | ${c.surfaces.reduce((n, s) => n + s.regressions.length, 0)} | ${c.liveSwitchKeepsFocusedNode} |`),
  '', `Surfaces: ${report.combos[0]?.surfaces.map((s) => s.id).join(', ')}, plus loader (starting, failed) with window.__lang=vi.`, '',
  'Regression = a new layoutScan violation or same-key per-axis overflow growth >1px, or (compared with en on the same surface) a changed size of sidebar/page-head/status/toolbar/table-foot/notices/dialog, any text block with more lines, or a page/main that scrolls only in vi.',
];
const viList = report.combos.flatMap((c) => c.surfaces.flatMap((s) => s.viViolations.map((v) => `- ${c.scaling}% ${c.window} ${s.id} ${v.scanTarget ?? 'initial'}: ${v.kind} ${v.selector} (${v.detail}) — **${v.classification}**: ${v.classificationReason}`)));
const loaderList = report.combos.flatMap((c) => c.loader.flatMap((s) => s.viViolations.map((v) => `- ${c.scaling}% ${c.window} loader-${s.state}: ${v.kind} ${v.selector} (${v.detail}) — **${v.classification}**: ${v.classificationReason}`)));
lines.push('', '## All vi violations', '', ...([...viList, ...loaderList].length ? [...viList, ...loaderList] : ['none']), '', 'No scan-artifact exemptions are applied. Every comparison uses the element-index key; every unmatched Vietnamese finding remains a regression. Settings rows are re-scanned after individually scrolling into view; matching includes the scroll target and clipping ancestor.');
fs.writeFileSync(path.join(outDir, 'overflow-report.md'), lines.join('\n') + '\n');
console.log(`vi regressions: ${report.regressions} (report: ${path.join(outDir, 'overflow-report.md')})`);
process.exit(report.regressions ? 1 : 0);
