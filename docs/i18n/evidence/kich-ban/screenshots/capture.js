const { chromium } = require('playwright');
const fs = require('node:fs');
const path = require('node:path');
const out = process.env.PW_ARTIFACT_DIR || path.resolve('docs/i18n/evidence/kich-ban/screenshots');
(async()=>{
 fs.mkdirSync(out,{recursive:true});
 const browser=await chromium.launch({headless:true,executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'});
 try {
 const page=await browser.newPage({viewport:{width:1090,height:483}});
 await page.route(/\/src\/main\.ts(\?.*)?$/, async route=>{
  const response=await route.fetch(); await route.fulfill({response,body:(await response.text()).replace('const store = new AppStore(client, role);','const store = window.__store = new AppStore(client, role);')});
 });
 await page.goto((process.env.KICH_BAN_APP_URL || 'http://127.0.0.1:5894/')+'?window=editor');
 await page.locator('#ed-name').waitFor(); await page.locator('#boot').waitFor({state:'detached'});
 await page.evaluate(async()=>{const {i18n}=await import('/src/i18n/index.ts');i18n.set('vi');});
 await page.getByRole('heading',{name:/kịch bản/i}).first().waitFor(); console.log('Editor heading:',await page.locator('h1').innerText());
 await page.screenshot({path:out+'/editor-title-vi.png'});
 await page.evaluate(()=>{window.__store.editor.conflicts=[{scriptId:'s2',field:'start_hotkey',name:'Shield refresh',hotkey:{modifiers:['ctrl'],key:'a'}}];});
 await page.getByRole('alertdialog').waitFor();
 await page.getByText(/của kịch bản/).waitFor();
 await page.screenshot({path:out+'/conflict-dialog-vi.png'});
 console.log('PASS editor title and conflict wording; screenshots '+out);
 } finally {await browser.close();}
})();
