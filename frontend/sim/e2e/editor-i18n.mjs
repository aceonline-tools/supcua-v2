import fs from 'node:fs';
const catalog = JSON.parse(fs.readFileSync(new URL('../../../locale/catalog.json', import.meta.url), 'utf8'));
export function languageHarness(lang = 'en') {
  if (!['en', 'vi'].includes(lang)) throw new Error(`Unsupported test language ${lang}`);
  const preferred = { Toggle: 'main.hotkeyToggle', Separate: 'main.hotkeySeparate', Key: 'editor.key', 'Toggle hotkey': 'editor.saveToggleHotkey', 'Start hotkey': 'editor.saveStartHotkey', 'Stop hotkey': 'editor.saveStopHotkey', 'Capture hotkey': 'settings.captureHotkey' };
  const text = en => {
    if (lang === 'en') return en;
    if (en.startsWith('Clear ')) return text('Clear') + ' ' + text(en.slice(6));
    if (en === 'Capture Capture hotkey') return catalog['settings.captureLabel'].vi.replace('{label}', text('Capture hotkey'));
    const entry = catalog[preferred[en]] ?? Object.values(catalog).find(e => e.en === en);
    if (!entry || typeof entry.vi !== 'string') throw new Error(`No test translation for ${en}`);
    return entry.vi;
  };
  async function expose(page) {
    await page.route(/\/src\/main\.ts(\?.*)?$/, async route => {
      const response = await route.fetch();
      const source = await response.text();
      await route.fulfill({ response, body: source.replace('const store = new AppStore(client, role);', 'const store = window.__editorTestStore = new AppStore(client, role);') });
    });
  }
  async function initialize(page) {
    const main = page.frameLocator('iframe[data-role=main]');
    await main.locator('.toolbar').waitFor();
    const frame = await (await main.locator('body').elementHandle()).ownerFrame();
    await frame.evaluate(async language => { await window.__editorTestStore.api.call('settings.update', { patch: { language } }); await window.__editorTestStore.loadSettings(); }, lang);
    await main.locator(`html[lang=${lang}]`).waitFor();
  }
  return { text, expose, initialize };
}
