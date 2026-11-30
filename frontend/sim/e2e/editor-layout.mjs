// PLAYWRIGHT_DIR=<installation> PW_CHROME=<optional executable> node editor-layout.mjs <sim URL> <evidence dir>
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
const require = createRequire(path.join(process.env.PLAYWRIGHT_DIR, 'package.json'));
const { chromium } = require('playwright');
const [base = 'http://127.0.0.1:5800', out = '/tmp/editor-layout-evidence'] = process.argv.slice(2);
fs.mkdirSync(out, { recursive: true });
const browser = await chromium.launch(process.env.PW_CHROME ? { executablePath: process.env.PW_CHROME } : { channel: 'chrome' });
const evidence = [];
try {
  for (const scaling of [100, 125, 150]) {
    const page = await browser.newPage({ viewport: { width: 1920, height: 1200 } });
    const errors = [];
    page.on('pageerror', e => { errors.push(String(e)); console.error(e); });
    await page.goto(`${base}/?s=${scaling}`);
    const main = page.frameLocator('iframe[data-role=main]');
    const shell = page.locator('.win[data-role=editor]');
    const ed = page.frameLocator('iframe[data-role=editor]');
    async function open() {
      await main.getByText('Defense buff', { exact: true }).click();
      await main.getByRole('button', { name: 'Edit', exact: true }).click();
      await page.locator('.win[data-role=editor][data-state=open]').waitFor();
      await ed.locator('#ed-name').waitFor();
    }
    async function close() {
      await ed.getByRole('button', { name: 'Close', exact: true }).click();
      await shell.waitFor({ state: 'detached' });
    }
    async function setActions(n) {
      await ed.getByRole('button', { name: 'Raw JSON', exact: true }).click();
      const input = ed.getByLabel('Script JSON');
      const script = JSON.parse(await input.inputValue());
      script.actions = Array.from({ length: n }, () => ({ type: 'delay', ms: 100 }));
      await input.fill(JSON.stringify(script));
      await ed.getByRole('button', { name: 'Apply', exact: true }).click();
      await ed.getByRole('dialog').waitFor({ state: 'detached' });
      assert.equal(await ed.locator('.action-row').count(), n);
    }
    const frame = () => page.frames().find(f => f.url().includes('window=editor'));
    async function metrics() {
      return frame().evaluate(() => {
        const rect = e => { const r = e.getBoundingClientRect(); return { top: r.top, bottom: r.bottom, width: r.width, height: r.height }; };
        const d = document.documentElement;
        const root = document.querySelector('#editor-root');
        const cols = [...document.querySelector('.editor-grid').children];
        const list = document.querySelector('.action-list .list');
        const buttons = [...document.querySelectorAll('.action-tools button')];
        return { viewport: [innerWidth, innerHeight], bottoms: [cols[0].firstElementChild, ...cols.slice(1)].map(e => rect(e).bottom),
          doc: [d.scrollWidth, d.clientWidth, d.scrollHeight, d.clientHeight], root: [root.scrollWidth, root.clientWidth, root.scrollHeight, root.clientHeight],
          list: { client: list.clientHeight, scroll: list.scrollHeight, top: list.scrollTop }, buttons: buttons.map(rect),
          content: [cols[0].firstElementChild,cols[1]].map(c=>{
            const r=c.getBoundingClientRect(),last=c.lastElementChild.getBoundingClientRect();
            return {card:r.height,content:last.bottom-r.top,leftover:r.bottom-last.bottom};
          }),
          formScroll: cols.slice(0, 2).map(e => ({ client: e.clientHeight, scroll: e.scrollHeight, overflow: getComputedStyle(e).overflowY })) };
      });
    }
    function check(m, many) {
      assert.ok(Math.max(...m.bottoms) - Math.min(...m.bottoms) <= 1, JSON.stringify(m));
      assert.ok(m.content.every(x=>x.leftover>=0 && x.leftover<=12), 'content gap '+JSON.stringify(m.content));
      assert.ok(m.doc[0] <= m.doc[1] && m.doc[2] <= m.doc[3], 'document scroll');
      assert.ok(m.root[0] <= m.root[1] && m.root[2] <= m.root[3], 'root scroll');
      assert.ok(m.formScroll.every(x => x.scroll <= x.client + 1 && x.overflow === 'auto'), 'form scroll '+JSON.stringify(m));
      assert.ok(Math.max(...m.buttons.map(x => x.top)) - Math.min(...m.buttons.map(x => x.top)) <= 1, 'tools wrap');
      assert.ok(m.buttons.every(x => x.bottom <= Math.max(...m.bottoms)), 'tools outside card');
      if (many) assert.ok(m.list.scroll > m.list.client && m.list.top > 0, 'many actions must scroll inside list');
    }
    await open();
    assert.equal(await shell.locator('[data-edge]').count(), 0);
    assert.equal(await page.locator('.win[data-role=main] [data-edge]').count(), 8);
    await setActions(3);
    await close();
    await open();
    const few = await metrics();
    check(few, false);
    const outer = await shell.getAttribute('data-outer');
    await page.screenshot({ path: path.join(out, `editor-${scaling}-3.png`) });
    await setActions(30);
    await ed.locator('.action-list .list').evaluate(e => { e.scrollTop = e.scrollHeight; });
    const many = await metrics(); check(many, true);
    assert.deepEqual(many.viewport, few.viewport);
    await page.screenshot({ path: path.join(out, `editor-${scaling}-30.png`) });
    await close(); await open();
    assert.equal(await shell.getAttribute('data-outer'), outer, 'fresh measured window differs with 30 actions');
    assert.deepEqual((await metrics()).viewport, few.viewport);
    // Exercise capture through real events. Long display is a renderer stress case, not a new valid hotkey rule.
    const heights = [];
    for (const [state, key] of [['empty', null], ['one', 'a'], ['several', 'Control+Shift+a']]) {
      const clear = ed.getByRole('button', { name: 'Clear Toggle hotkey' });
      if (await clear.count()) await clear.click();
      if (key) {
        await ed.getByRole('button', { name: 'Raw JSON', exact: true }).click();
        const input = ed.getByLabel('Script JSON');
        const script = JSON.parse(await input.inputValue());
        script.toggle_hotkey = { modifiers: state === 'several' ? ['ctrl', 'shift'] : [], key: 'a' };
        await input.fill(JSON.stringify(script));
        await ed.getByRole('button', { name: 'Apply', exact: true }).click();
        await ed.getByRole('dialog').waitFor({state:'detached'});
      }
      const field = ed.getByLabel('Toggle hotkey', { exact: true });
      heights.push(await field.evaluate(e => e.getBoundingClientRect().height));
      await ed.locator('.hk').screenshot({ path: path.join(out, `after-${scaling}-${state}.png`) });
      const padding = await field.evaluate(e => {
        const chip = e.querySelector('kbd'); if (!chip) return true;
        const a = e.getBoundingClientRect(), b = chip.getBoundingClientRect();
        return b.top > a.top + 1 && b.bottom < a.bottom - 1;
      });
      assert.ok(padding, 'chip touches field border');
    }
    assert.equal(new Set(heights).size, 1, 'capture height jumped');
    await ed.getByLabel('Toggle hotkey', { exact: true }).evaluate(e => { e.querySelector('kbd').textContent = 'Ctrl+Shift+Alt+Win+VeryLongKeySequence'.repeat(8); });
    assert.ok(await ed.getByLabel('Toggle hotkey', { exact: true }).evaluate(e => e.scrollWidth <= e.clientWidth), 'long chip escapes field');
    await ed.locator('.hk').screenshot({ path: path.join(out, `after-${scaling}-long.png`) });
    // The simulator mocks only Settings keyboard capture; builder height is checked directly.
    assert.equal(await ed.getByLabel('Key', { exact: true }).evaluate(e => e.getBoundingClientRect().height), heights[0]);
    // Real key-sequence editor: empty, one, several, and maximum length stay inside one field height.
    await ed.getByRole('button', {name:'Raw JSON',exact:true}).click();
    const rawInput = ed.getByLabel('Script JSON');
    const keyScript = JSON.parse(await rawInput.inputValue());
    keyScript.actions[0] = {type:'key_press', keys:Array.from({length:32},()=>({key:'a',mods:['ctrl','shift']})), key_delay_ms:50};
    await rawInput.fill(JSON.stringify(keyScript));
    await ed.getByRole('button',{name:'Apply',exact:true}).click();
    await ed.getByRole('dialog').waitFor({state:'detached'});
    await ed.locator('.action-row').first().dblclick();
    const preview = ed.getByLabel('Key sequence', {exact:true});
    const sequenceHeights = [];
    for (const count of [32, 3, 1, 0]) {
      while (await ed.locator('.chip').count() > count) await ed.locator('.chip button[aria-label^="Remove"]').last().click();
      sequenceHeights.push(await preview.evaluate(e=>e.getBoundingClientRect().height));
      assert.ok(await preview.evaluate(e=>e.scrollWidth<=e.clientWidth), 'sequence escaped preview');
      await preview.screenshot({path:path.join(out,`sequence-${scaling}-${count}.png`)});
    }
    assert.equal(new Set(sequenceHeights).size,1);
    await ed.getByRole('button',{name:'Cancel',exact:true}).click();
    // Separate mode must preserve size and bottom alignment.
    await ed.getByLabel('Separate', { exact: true }).check();
    await ed.locator('.action-list .list').evaluate(e=>{e.scrollTop=e.scrollHeight;});
    const separate = await metrics();
    check(separate, true);
    assert.deepEqual(separate.viewport,few.viewport,'mode radio changed window size');
    assert.ok(Math.abs(separate.content[0].content-few.content[0].content)<=2,'mode natural content heights differ');
    await page.screenshot({path:path.join(out,`editor-${scaling}-separate.png`)});
    await close();
    await main.getByRole('button', { name: 'Settings', exact: true }).click();
    const settings = main.locator('.hk-rec-value');
    await settings.first().waitFor();
    const settingHeights = await settings.evaluateAll(es => es.map(e => e.getBoundingClientRect().height));
    assert.ok(settingHeights.every(h => h === heights[0]));
    await main.getByRole('button', { name: 'Capture Capture hotkey', exact: true }).click();
    await page.keyboard.press('Control+Shift+q');
    await main.locator('.hk-rec-value[aria-label="Capture hotkey"] kbd').waitFor();
    assert.deepEqual(await settings.evaluateAll(es => es.map(e => e.getBoundingClientRect().height)), settingHeights);
    await main.locator('.hk-rec').last().screenshot({ path: path.join(out, `settings-${scaling}-several.png`) });
    assert.deepEqual(errors, []);
    evidence.push({ scaling, outer, few, many, separate, heights, settingHeights, errors });
    await page.close();
  }
  // Force both width and height clamping. Each form control must be revealable inside its own scrollport.
  const smallPage=await browser.newPage({viewport:{width:1920,height:1200}});
  await smallPage.goto(`${base}/?s=125&workw=1366&workh=400`);
  const sm=smallPage.frameLocator('iframe[data-role=main]');
  await sm.getByRole('button',{name:'New',exact:true}).click();
  await smallPage.locator('.win[data-role=editor][data-state=open]').waitFor();
  const sf=smallPage.frames().find(f=>f.url().includes('window=editor'));
  const reach=await sf.evaluate(()=>{
   const ports=[document.querySelector('.script-col'),document.querySelector('.add-col')];
   return ports.map(port=>{
    const controls=[...port.querySelectorAll('input,button')];
    return {client:port.clientHeight,scroll:port.scrollHeight,controls:controls.map(control=>{
     control.scrollIntoView({block:'nearest',inline:'nearest'});
     const a=port.getBoundingClientRect(),b=control.getBoundingClientRect();
     return {label:control.getAttribute('aria-label')||control.textContent||control.id,reachable:b.top>=a.top-1 && b.bottom<=a.bottom+1};
    })};
   });
  });
  assert.ok(reach.every(p=>p.scroll>p.client && p.controls.every(c=>c.reachable)),JSON.stringify(reach));
  const smallDoc=await sf.evaluate(()=>[document.documentElement.scrollHeight,document.documentElement.clientHeight,document.documentElement.scrollWidth,document.documentElement.clientWidth]);
  assert.ok(smallDoc[0]<=smallDoc[1] && smallDoc[2]<=smallDoc[3]);
  await smallPage.screenshot({path:path.join(out,'editor-clamped-125.png')});
  evidence.push({clamped:true,work:[1366,400],outer:await smallPage.locator('.win[data-role=editor]').getAttribute('data-outer'),reach,doc:smallDoc});
  await smallPage.close();
} finally {
  fs.writeFileSync(path.join(out, 'layout-results.json'), JSON.stringify(evidence, null, 2));
  await browser.close();
}
console.log(JSON.stringify(evidence.map(({scaling,outer,heights}) => ({scaling,outer,heights}))));
