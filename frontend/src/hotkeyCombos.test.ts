import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { createClient, ApiError } from './api/client';
import { MockBackend, defaultSeed } from './api/mock';
import { i18n } from './i18n';
import { AppStore } from './lib/store.svelte';
import { formatHotkey } from './lib/format';
import { strokesOfHotkey, strokesText } from './lib/keycaps';
import { isBareTypable } from './lib/hotkeyAdvice';
import { saveErrorMessage } from './lib/saveError';
import type { HotkeyConflict, Script } from './api/types';
import HotkeyRecorder from './components/HotkeyRecorder.svelte';
import Settings from './components/Settings.svelte';
import ConflictDialog from './components/ConflictDialog.svelte';
import App from './App.svelte';

const settle = async () => { for (let i = 0; i < 8; i++) { await new Promise((r) => setTimeout(r, 0)); flushSync(); } };
const key = (type: 'keydown' | 'keyup', code: string, k = code, init: KeyboardEventInit = {}) =>
  window.dispatchEvent(new KeyboardEvent(type, { code, key: k, bubbles: true, cancelable: true, ...init }));

afterEach(() => { i18n.set('en'); });

describe('combo display and advisory rule', () => {
  it('formats modifiers incl. Win in canonical order', () => {
    expect(formatHotkey({ modifiers: ['ctrl', 'shift'], key: 'f9' })).toBe('ctrl + shift + f9');
    expect(formatHotkey({ modifiers: ['ctrl', 'alt', 'shift', 'win'], key: 'f9' })).toBe('ctrl + alt + shift + win + f9');
    expect(strokesText(strokesOfHotkey({ modifiers: ['win'], key: 'd' }))).toBe('win + d');
  });
  it('flags only a bare letter or digit', () => {
    const h = (modifiers: string[], k: string) => ({ modifiers, key: k });
    for (const k of ['a', 's', 'W', '0', '7']) expect(isBareTypable(h([], k))).toBe(true);
    expect(isBareTypable(h(['ctrl'], 'a'))).toBe(false);
    expect(isBareTypable(h(['win'], 'd'))).toBe(false);
    expect(isBareTypable(h([], 'f9'))).toBe(false);
    expect(isBareTypable(h([], 'rctrl'))).toBe(false);
    expect(isBareTypable(h([], 'space'))).toBe(false);
    expect(isBareTypable(null)).toBe(false);
  });
});

describe('Settings recorder', () => {
  let mock: MockBackend; let store: AppStore; let host: HTMLElement; let cmp: ReturnType<typeof mount>;
  beforeEach(async () => {
    mock = new MockBackend();
    store = new AppStore(createClient(mock));
    await store.init(); await store.loadSettings();
    host = document.createElement('div'); document.body.append(host);
    cmp = mount(Settings, { target: host, props: { store } });
    flushSync();
  });
  afterEach(() => { unmount(cmp); host.remove(); });
  const btn = (f: string) => host.querySelector<HTMLButtonElement>(`[data-testid="capture-${f}"]`)!;
  const q = (id: string) => host.querySelector(`[data-testid="${id}"]`);
  const record = async (f: string, ...events: [string, string, KeyboardEventInit?][]) => {
    btn(f).click(); await settle();
    for (const [code, k, init] of events) { key('keydown', code, k, init); key('keyup', code, k, init); }
    await settle();
  };

  it('shows the combo hint only for an empty hotkey, not while a combo is set or recording', () => {
    expect(q('hint-global_hotkey')).toBeNull();
    btn('global_hotkey').click();
    flushSync();
    expect(q('hint-global_hotkey')).toBeNull();
    expect(host.textContent).toContain('Press a key, combo or modifiers');
    const h2 = document.createElement('div'); document.body.append(h2);
    const empty = mount(HotkeyRecorder, { target: h2, props: { label: 'Global hotkey', value: '', field: 'global_hotkey', api: store.api, save: async () => ({ ok: true }) as never } });
    flushSync();
    expect(h2.querySelector('[data-testid="hint-global_hotkey"]')!.textContent).toContain('just modifiers (e.g. Ctrl+Shift)');
    expect(h2.querySelector('.hk-rec [data-testid="hint-global_hotkey"]')).toBeNull();
    unmount(empty); h2.remove();
  });
  it('puts the capture description and advisory under the label, not in the control column', async () => {
    const row = btn('capture_hotkey').closest('.setting-row')!;
    expect(row.querySelector('.hk-rec-text p')!.textContent).toContain('cursor');
    await record('capture_hotkey', ['KeyS', 's']);
    const adv = q('advisory-capture_hotkey')!;
    expect(adv.closest('.hk-rec-text')).not.toBeNull();
    expect(adv.closest('.hk-rec')).toBeNull();
  });
  it('records a Win combo and displays it', async () => {
    await record('global_hotkey', ['KeyG', 'g', { ctrlKey: true, metaKey: true }]);
    expect(store.settings!.global_hotkey).toBe('Ctrl + Win + G');
    expect(host.querySelector('[data-keycaps="ctrl + win + g"]')).not.toBeNull();
    expect(q('advisory-global_hotkey')).toBeNull();
  });
  it('advises on a bare letter and digit, not on combos, F-keys or modifier taps', async () => {
    await record('capture_hotkey', ['AltLeft', 'Alt']);
    expect(q('advisory-capture_hotkey')).toBeNull();
    expect(store.settings!.capture_hotkey).toBe('lalt');
    await record('capture_hotkey', ['KeyS', 's']);
    expect(q('advisory-capture_hotkey')!.textContent).toContain('also fires while you type in game chat');
    expect(q('advisory-capture_hotkey')!.textContent).toContain('Ctrl+S');
    expect(q('hint-capture_hotkey')).toBeNull();
    await record('capture_hotkey', ['Digit5', '5']);
    expect(q('advisory-capture_hotkey')!.textContent).toContain('Ctrl+5');
    await record('capture_hotkey', ['KeyS', 's', { ctrlKey: true }]);
    expect(q('advisory-capture_hotkey')).toBeNull();
    await record('capture_hotkey', ['F9', 'F9']);
    expect(q('advisory-capture_hotkey')).toBeNull();
  });
  it('says another app or Windows owns a refused hotkey', async () => {
    await record('global_hotkey', ['F12', 'F12', { ctrlKey: true, altKey: true }]);
    expect(host.textContent).toContain('In use by another app or reserved by Windows');
  });
  it('names the script that already uses the hotkey', async () => {
    const orig = mock.call.bind(mock);
    mock.call = (async (m: string, p: unknown) => {
      if (m === 'settings.update') throw new ApiError({ code: 'HOTKEY_CONFLICT', message: 'c', conflicts: [{ scriptId: 's1', name: 'Heal', field: 'start_hotkey', hotkey: { modifiers: ['ctrl'], key: 'k' } }] });
      return orig(m, p);
    }) as typeof mock.call;
    await record('global_hotkey', ['KeyK', 'k', { ctrlKey: true }]);
    expect(host.textContent).toContain('Used by script “Heal”');
  });
  it('shows the restore failure', async () => {
    const orig = mock.call.bind(mock);
    mock.call = (async (m: string, p: unknown) => {
      if (m === 'settings.update') throw new ApiError({ code: 'HOTKEY_RESTORE_FAILED', message: 'r' });
      return orig(m, p);
    }) as typeof mock.call;
    await record('global_hotkey', ['F8', 'F8']);
    expect(host.textContent).toContain('Could not restore old hotkey');
  });
});

describe('conflict dialog', () => {
  const mk = (conflicts: HotkeyConflict[]) => {
    const ed = { conflicts, resolveConflict: vi.fn() };
    const host = document.createElement('div'); document.body.append(host);
    const cmp = mount(ConflictDialog, { target: host, props: { ed: ed as never } });
    flushSync();
    return { ed, host, done: () => { unmount(cmp); host.remove(); } };
  };
  const hk = { modifiers: ['ctrl'], key: 'k' };
  it('keeps the override question for another script', () => {
    const d = mk([{ scriptId: 'x', name: 'Heal', field: 'start_hotkey', hotkey: hk }]);
    expect(d.host.textContent).toContain('script “Heal”');
    expect(d.host.textContent).toContain('Yes');
    d.done();
  });
  it('hides override for a self conflict and names the field', () => {
    const d = mk([{ kind: 'self', scriptId: 'x', name: 'Me', field: 'toggle_hotkey', hotkey: hk }]);
    expect(d.host.textContent).toContain('already used by this script’s Toggle hotkey');
    expect(d.host.textContent).not.toContain('Yes');
    d.host.querySelector<HTMLButtonElement>('button')!.click();
    expect(d.ed.resolveConflict).toHaveBeenCalledWith(false);
    d.done();
  });
  it('hides override for an app conflict and names the app hotkey, even mixed with a script conflict', () => {
    const d = mk([{ kind: 'app', field: 'global_hotkey', hotkey: hk }, { scriptId: 'x', name: 'Heal', field: 'start_hotkey', hotkey: hk }]);
    expect(d.host.textContent).toContain('reserved for the app’s Global hotkey');
    expect(d.host.textContent).toContain('script “Heal”');
    expect(d.host.textContent).not.toContain('Yes');
    expect(d.host.querySelectorAll('button')).toHaveLength(1);
    d.done();
  });
});

describe('save errors', () => {
  const script = { toggle_hotkey: { modifiers: ['ctrl', 'win'], key: 'f9' } } as unknown as Script;
  it('explains register failure and self/app conflicts', () => {
    expect(saveErrorMessage(new ApiError({ code: 'HOTKEY_REGISTER_FAILED', message: 'x', field: 'toggle_hotkey' }), script))
      .toBe('Toggle hotkey ctrl + win + f9 is in use by another app or reserved by Windows. Choose another hotkey.');
    expect(saveErrorMessage(new ApiError({ code: 'HOTKEY_CONFLICT', message: 'x', field: 'toggle_hotkey', conflicts: [{ kind: 'self', field: 'start_hotkey', hotkey: script.toggle_hotkey! }] }), script))
      .toContain('already used by another hotkey of this script');
    expect(saveErrorMessage(new ApiError({ code: 'HOTKEY_CONFLICT', message: 'x', field: 'toggle_hotkey', conflicts: [{ kind: 'app', field: 'overlay_hotkey', hotkey: script.toggle_hotkey! }] }), script))
      .toContain('reserved for the app’s Overlay hotkey');
  });
});

describe('hotkey_failures banner', () => {
  let host: HTMLElement; let cmp: ReturnType<typeof mount>; let store: AppStore;
  beforeEach(async () => {
    vi.useFakeTimers();
    host = document.createElement('div'); document.body.replaceChildren(host);
    store = new AppStore(createClient(new MockBackend(defaultSeed())));
    const init = store.init();
    cmp = mount(App, { target: host, props: { store, copy: async () => {} } });
    await vi.advanceTimersByTimeAsync(60_000); await init;
  });
  afterEach(() => { unmount(cmp); vi.useRealTimers(); });
  const set = (f: unknown) => { store.state = { ...store.state!, hotkey_failures: f as never }; flushSync(); };
  it('is absent without failures and lists the affected hotkeys', () => {
    expect(host.querySelector('[data-testid="hotkey-failures"]')).toBeNull();
    set([
      { kind: 'script', scriptId: 's1', name: 'Heal', field: 'start_hotkey', hotkey: { modifiers: ['ctrl'], key: 'f9' }, display: 'ctrl + f9', code: 'HOTKEY_REGISTER_FAILED' },
      { kind: 'app', field: 'overlay_hotkey', hotkey: { modifiers: ['win'], key: 'o' }, display: 'win + o', code: 'HOTKEY_REGISTER_FAILED' },
    ]);
    const t = host.querySelector('[data-testid="hotkey-failures"]')!.textContent!;
    expect(t).toContain('Script “Heal”: Start hotkey ctrl + f9 is in use by another app or reserved by Windows');
    expect(t).toContain('Overlay hotkey win + o is in use by another app or reserved by Windows');
    host.querySelector<HTMLButtonElement>('[data-testid="hotkey-failures"] button')!.click(); flushSync();
    expect(host.querySelector('[data-testid="hotkey-failures"]')).toBeNull();
  });
  it('caps the list and counts the rest', () => {
    set(Array.from({ length: 5 }, (_, i) => ({ kind: 'app', field: 'global_hotkey', hotkey: null, display: `f${i + 1}`, code: 'HOTKEY_REGISTER_FAILED' })));
    expect(host.querySelector('[data-testid="hotkey-failures"]')!.textContent).toContain('and 2 more');
  });
});

describe('Settings conflict result', () => {
  it('carries the raw field id (translated at render)', async () => {
    const mock = new MockBackend(); const store = new AppStore(createClient(mock));
    await store.init(); await store.loadSettings();
    const orig = mock.call.bind(mock);
    mock.call = (async (m: string, p: unknown) => {
      if (m === 'settings.update') throw new ApiError({ code: 'HOTKEY_CONFLICT', message: 'c', conflicts: [{ scriptId: 's1', name: 'Heal', field: 'start_hotkey', hotkey: { modifiers: ['ctrl'], key: 'k' } }] });
      return orig(m, p);
    }) as typeof mock.call;
    expect(await store.updateSettings({ global_hotkey: 'Ctrl + K' })).toMatchObject({ ok: false, code: 'HOTKEY_CONFLICT', conflict: { name: 'Heal', field: 'start_hotkey' } });
  });
});

describe('BUSY (another hotkey change in flight)', () => {
  it('Settings recorder shows a retry message, not "invalid"', async () => {
    const mock = new MockBackend(); const store = new AppStore(createClient(mock));
    await store.init(); await store.loadSettings();
    const host = document.createElement('div'); document.body.append(host);
    const cmp = mount(Settings, { target: host, props: { store } });
    flushSync();
    mock.hotkeyBusy = true;
    host.querySelector<HTMLButtonElement>('[data-testid="capture-global_hotkey"]')!.click(); await settle();
    key('keydown', 'F8', 'F8'); key('keyup', 'F8', 'F8'); await settle();
    expect(host.textContent).toContain('Another change in progress');
    expect(host.textContent).not.toContain('Invalid or already used');
    expect(store.error).toBeNull();
    unmount(cmp); host.remove();
  });
  it('editor save toast says another hotkey change is in progress', () => {
    expect(saveErrorMessage(new ApiError({ code: 'BUSY', message: 'x' }), {} as Script)).toContain('Another hotkey change is in progress');
  });
  it('the real EditorStore surfaces BUSY from editor.save as that toast', async () => {
    const { editorStore } = await import('./lib/test-editor');
    const mock = new MockBackend();
    const app = await editorStore(mock, 's3');
    mock.hotkeyBusy = true;
    app.editor.markDirty();
    const closing = app.editor.guard();
    await vi.waitFor(() => expect(app.editor.saveError).toContain('Another hotkey change is in progress'));
    app.editor.keepEditing();
    await closing;
  });
});
