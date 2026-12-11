import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { createClient, ApiError } from './api/client';
import { MockBackend, defaultSeed } from './api/mock';
import { i18n } from './i18n';
import { AppStore } from './lib/store.svelte';
import { formatHotkey, parseHotkey } from './lib/format';
import { strokesOfHotkey, strokesOfLabel, strokesText } from './lib/keycaps';
import { isBareTypable } from './lib/hotkeyAdvice';
import { layoutSwitchGesture, overlap, REASON_MSG, chordReason } from './lib/chord';
import { saveErrorMessage } from './lib/saveError';
import type { Script } from './api/types';
import HotkeyRecorder from './components/HotkeyRecorder.svelte';
import Settings from './components/Settings.svelte';
import ConflictDialog from './components/ConflictDialog.svelte';
import App from './App.svelte';

const settle = async () => { for (let i = 0; i < 8; i++) { await new Promise((r) => setTimeout(r, 0)); flushSync(); } };
const key = (type: 'keydown' | 'keyup', code: string, k = code) => window.dispatchEvent(new KeyboardEvent(type, { code, key: k, bubbles: true, cancelable: true }));
const chord = (h: string[]) => ({ modifiers: h, key: '' });
afterEach(() => { i18n.set('en'); });

describe('chord format and display', () => {
  it('formats and parses sided chords, never with a trailing separator', () => {
    expect(formatHotkey(chord(['lctrl', 'lshift']))).toBe('lctrl + lshift');
    expect(parseHotkey('lctrl + lshift')).toEqual(chord(['lctrl', 'lshift']));
    expect(parseHotkey('ctrl + shift')).toEqual(chord(['ctrl', 'shift']));
    expect(parseHotkey('ctrl + lshift')).toEqual({ modifiers: ['ctrl'], key: 'lshift' });
    expect(parseHotkey('rctrl')).toEqual({ modifiers: [], key: 'rctrl' });
    expect(parseHotkey('ctrl + f9')).toEqual({ modifiers: ['ctrl'], key: 'f9' });
  });
  it('shows one keycap per sided modifier, like a bare rctrl', () => {
    expect(strokesText(strokesOfHotkey(chord(['lctrl', 'lshift'])))).toBe('lctrl + lshift');
    expect(strokesOfLabel('rctrl + ralt')).toEqual([['rctrl', 'ralt']]);
    expect(strokesOfHotkey(null)).toEqual([]);
  });
  it('overlap follows hotkey.Overlap', () => {
    expect(overlap(chord(['ctrl', 'shift']), chord(['lctrl', 'rshift']))).toBe(true);
    expect(overlap(chord(['lctrl', 'lshift']), chord(['rctrl', 'rshift']))).toBe(false);
    expect(overlap(chord(['lctrl', 'lshift']), { modifiers: [], key: 'lctrl' })).toBe(true);
    expect(overlap(chord(['lctrl', 'lshift']), { modifiers: ['ctrl'], key: 'k' })).toBe(false);
  });
  it('validates reasons in Go order', () => {
    expect(chordReason(['lctrl', 'lwin'])).toBeNull();
    expect(chordReason(['rwin', 'lshift'])).toBeNull();
    expect(chordReason(['lctrl', 'lwin'], false)).toBe('modifier_only_win_disabled');
    expect(chordReason(['lctrl', 'rctrl'])).toBe('modifier_only_same_family');
    expect(chordReason(['lctrl'])).toBe('modifier_only_too_few');
    expect(chordReason(['lctrl', 'foo'])).toBe('modifier_only_unknown_modifier');
      });
});

describe('layout-switch gesture', () => {
  it('matches by family set against any active entry, ignoring sides', () => {
    expect(layoutSwitchGesture(chord(['lctrl', 'lshift']), ['ctrl+shift'])).toBe('Ctrl+Shift');
    expect(layoutSwitchGesture(chord(['rctrl', 'rshift']), ['alt+shift', 'ctrl+shift'])).toBe('Ctrl+Shift');
    expect(layoutSwitchGesture(chord(['lalt', 'lshift']), ['alt+shift'])).toBe('Alt+Shift');
    expect(layoutSwitchGesture(chord(['lctrl', 'lalt']), ['ctrl+shift', 'alt+shift'])).toBeNull();
    expect(layoutSwitchGesture(chord(['ctrl', 'alt', 'shift']), ['ctrl+shift'])).toBeNull();
    expect(layoutSwitchGesture(chord(['lctrl', 'lshift']), ['grave'])).toBeNull();
    expect(layoutSwitchGesture(chord(['lctrl', 'lshift']), [])).toBeNull();
    expect(layoutSwitchGesture({ modifiers: ['ctrl'], key: 'f9' }, ['ctrl+shift'])).toBeNull();
  });
});

describe('Settings recorder with chords', () => {
  let mock: MockBackend; let store: AppStore; let host: HTMLElement; let cmp: ReturnType<typeof mount>;
  const mountSettings = async (layout: string[] = []) => {
    const seed = defaultSeed(); seed.settings.os_layout_switch = layout;
    mock = new MockBackend(seed); store = new AppStore(createClient(mock));
    await store.init(); await store.loadSettings();
    host = document.createElement('div'); document.body.append(host);
    cmp = mount(Settings, { target: host, props: { store } }); flushSync();
  };
  afterEach(() => { unmount(cmp); host.remove(); });
  const q = (id: string) => host.querySelector(`[data-testid="${id}"]`);
  const hold = async (f: string, codes: string[]) => {
    (q(`capture-${f}`) as HTMLButtonElement).click(); await settle();
    for (const c of codes) key('keydown', c);
    for (const c of [...codes].reverse()) key('keyup', c);
    await settle();
  };

  it('records two sided modifiers as a chord with sided keycaps', async () => {
    await mountSettings();
    await hold('global_hotkey', ['ControlLeft', 'ShiftLeft']);
    expect(store.settings?.global_hotkey).toBe('lctrl + lshift');
    expect(host.querySelector('[aria-label="Global hotkey"] [data-keycaps]')!.getAttribute('data-keycaps')).toBe('lctrl + lshift');
    expect(q('advisory-global_hotkey')).toBeNull();
    expect(q('layout-advisory-global_hotkey')).toBeNull();
  });
  it('hint mentions modifier-only, recording text too, and the elevation note is reachable', async () => {
    await mountSettings();
    const empty = document.createElement('div'); document.body.append(empty);
    const c = mount(HotkeyRecorder, { target: empty, props: { label: 'G', value: '', field: 'global_hotkey', api: store.api, save: async () => ({ ok: true }) } });
    flushSync();
    expect(empty.querySelector('[data-testid="hint-global_hotkey"]')!.textContent).toBe('Click Capture, then press a key, a combination, or just modifiers (e.g. Ctrl+Shift) and release.');
    unmount(c); empty.remove();
    (q('capture-global_hotkey') as HTMLButtonElement).click(); await settle();
    expect(host.textContent).toContain('Press a key, combo or modifiers');
    expect(q('hotkey-elevation-note')!.textContent).toBe("If your game runs as administrator, run supcua as administrator too, or modifier-only hotkeys can't see keys pressed in it.");
  });
  it('shows the layout advisory for a matching family, in the advisory slot', async () => {
    await mountSettings(['ctrl+shift']);
    await hold('global_hotkey', ['ControlRight', 'ShiftRight']);
    expect(q('layout-advisory-global_hotkey')!.textContent).toBe('Windows also uses Ctrl+Shift to switch keyboard layout; both will happen.');
    expect(q('layout-advisory-global_hotkey')!.className).toContain('hk-advisory');
    expect(q('advisory-global_hotkey')).toBeNull();
    expect(store.settings?.global_hotkey).toBe('rctrl + rshift');
  });
  it('shows no layout advisory otherwise, and no chat advisory for a chord', async () => {
    await mountSettings(['alt+shift']);
    await hold('global_hotkey', ['ControlLeft', 'ShiftLeft']);
    expect(q('layout-advisory-global_hotkey')).toBeNull();
    expect(q('advisory-global_hotkey')).toBeNull();
    expect(isBareTypable(chord(['lctrl', 'lshift']))).toBe(false);
  });
  it('accepts a Win chord with no error', async () => {
    await mountSettings();
    await hold('global_hotkey', ['ControlLeft', 'MetaLeft']);
    expect(q('error-global_hotkey')).toBeNull();
    expect(host.querySelectorAll('[role="alert"]')).toHaveLength(0);
    expect(store.settings?.global_hotkey).toBe('lctrl + lwin');
  });
  it('names the overlapping fixed hotkey when two app hotkeys overlap', async () => {
    await mountSettings();
    await hold('overlay_hotkey', ['ControlLeft', 'ShiftLeft']);
    await hold('capture_hotkey', ['ShiftLeft']);
    expect(host.textContent).toContain('Overlaps Overlay hotkey');
    expect(q('error-capture_hotkey')!.textContent).toContain('overlaps the Overlay hotkey “lctrl + lshift”');
  });
  it('names the overlap whichever field Go reports: the earlier field recorded last', async () => {
    await mountSettings();
    await hold('capture_hotkey', ['ShiftLeft']);
    expect(store.settings?.capture_hotkey).toBe('lshift');
    await hold('global_hotkey', ['ControlLeft', 'ShiftLeft']);
    expect(mock.calls.filter((c) => c.method === 'settings.update').at(-1)).toBeTruthy();
    expect(q('error-global_hotkey')!.textContent).toContain('overlaps the Capture hotkey “lshift”');
    expect(host.textContent).toContain('Overlaps Capture hotkey');
    expect(store.settings?.global_hotkey).toBe('rctrl');
  });
  it('mock reports the later field of an overlapping pair, like bridge/settings.go', async () => {
    await mountSettings();
    await store.updateSettings({ capture_hotkey: 'lshift' });
    const r = await store.updateSettings({ global_hotkey: 'lctrl + lshift' });
    expect(r).toMatchObject({ ok: false, code: 'HOTKEY_CONFLICT', conflict: { field: 'capture_hotkey', hotkey: 'lshift', app: true } });
    await expect(mock.call('settings.update', { patch: { global_hotkey: 'lctrl + lshift' } })).rejects.toMatchObject({ body: { field: 'capture_hotkey' } });
  });
  for (const [reason, text] of [
    ['modifier_only_win_disabled', "Win can't be part of a modifier-only hotkey"],
    ['modifier_only_same_family', 'Use two different modifiers, not both sides of the same one'],
    ['modifier_only_too_few', 'A modifier-only hotkey needs at least two different modifiers'],
    ['modifier_only_unknown_modifier', "That isn't a modifier key"],
  ] as const) {
    it(`renders the ${reason} message (Settings and script save)`, async () => {
      mock = new MockBackend(); store = new AppStore(createClient(mock)); await store.init();
      host = document.createElement('div'); document.body.append(host);
      cmp = mount(HotkeyRecorder, { target: host, props: { label: 'G', value: '', field: 'global_hotkey', api: store.api, save: async () => ({ ok: false, code: 'INVALID_SETTING', reason }) } });
      flushSync();
      (q('capture-global_hotkey') as HTMLButtonElement).click(); await settle();
      mock.push('settings.capture.hotkey', { capture_id: mock['settingsCap']!.id, field: 'global_hotkey', hotkey: chord(['lctrl', 'lshift']), display: 'lctrl + lshift' });
      await settle();
      expect(q('error-global_hotkey')!.textContent).toBe(text);
      expect(REASON_MSG[reason]).toBeTruthy();
      const err = new ApiError({ code: 'HOTKEY_INVALID', message: 'x', field: 'toggle_hotkey', reason });
      expect(saveErrorMessage(err, { toggle_hotkey: chord(['lctrl']) } as unknown as Script)).toBe(`Toggle hotkey: ${text}.`);
      unmount(cmp);
    });
  }
  it('keeps the generic message for an invalid hotkey with no reason', () => {
    expect(saveErrorMessage(new ApiError({ code: 'HOTKEY_INVALID', message: 'x', field: 'toggle_hotkey' }), { toggle_hotkey: { modifiers: [], key: 'zz' } } as unknown as Script)).toContain('cannot be used');
  });
});

describe('overlap conflicts in the script editor', () => {
  const mk = (conflicts: unknown[], script: unknown) => {
    const ed = { conflicts, script, resolveConflict: vi.fn() };
    const host = document.createElement('div'); document.body.append(host);
    const cmp = mount(ConflictDialog, { target: host, props: { ed: ed as never } }); flushSync();
    return { host, done: () => { unmount(cmp); host.remove(); } };
  };
  const mine = { hotkey_mode: 'toggle', toggle_hotkey: chord(['lctrl', 'lshift']), name: 'Me' };
  it('names the other script, app hotkey and own field with both hotkeys', () => {
    let d = mk([{ scriptId: 'x', name: 'Heal', field: 'toggle_hotkey', hotkey: chord(['ctrl', 'shift']) }], mine);
    expect(d.host.textContent).toContain('Hotkey “lctrl + lshift” overlaps the Toggle hotkey “ctrl + shift” of script “Heal”');
    d.done();
    d = mk([{ kind: 'app', field: 'global_hotkey', hotkey: chord(['ctrl', 'shift']) }], mine);
    expect(d.host.textContent).toContain('overlaps the app’s Global hotkey “ctrl + shift”');
    expect(d.host.textContent).not.toContain('Yes');
    d.done();
    d = mk([{ kind: 'self', field: 'start_hotkey', hotkey: chord(['lctrl', 'lshift']) }], { hotkey_mode: 'separate', start_hotkey: chord(['lctrl', 'lshift']), stop_hotkey: chord(['ctrl', 'shift']), name: 'Me' });
    expect(d.host.textContent).toContain('overlaps this script’s Stop hotkey “ctrl + shift”');
    d.done();
  });
  it('keeps the plain wording for an equal hotkey', () => {
    const d = mk([{ scriptId: 'x', name: 'Heal', field: 'toggle_hotkey', hotkey: chord(['lctrl', 'lshift']) }], mine);
    expect(d.host.textContent).toContain('conflicts with the Toggle hotkey of script “Heal”');
    d.done();
  });
  it('mock editor.save follows Go: overlap conflicts and reasons', async () => {
    const mock = new MockBackend();
    const { editorStore } = await import('./lib/test-editor');
    const app = await editorStore(mock, 's3');
    app.editor.script!.toggle_hotkey = chord(['lctrl', 'lwin']);
    const win = await mock.call('editor.save', { sessionId: app.editor.sessionId, script: $state_snapshot(app.editor.script) });
    expect(win).toBeDefined();
    app.editor.script!.toggle_hotkey = chord(['lctrl', 'rctrl']);
    await expect(mock.call('editor.save', { sessionId: app.editor.sessionId, script: $state_snapshot(app.editor.script) })).rejects.toMatchObject({ code: 'HOTKEY_INVALID', body: { reason: 'modifier_only_same_family' } });
  });
});
const $state_snapshot = <T,>(x: T): T => JSON.parse(JSON.stringify(x));

describe('mock host capture records the maximal simultaneous set', () => {
  it('Ctrl↓ Shift↓ Ctrl↑ Alt↓ Shift↑ Alt↑ records ctrl+shift, not three families', async () => {
    const mock = new MockBackend();
    const seen: Array<{ modifiers: string[] }> = [];
    mock.subscribe((name, p) => { if (name === 'settings.capture.hotkey') seen.push((p as { hotkey: { modifiers: string[] } }).hotkey); });
    await mock.call('settings.capture.start', { field: 'global_hotkey' });
    const m = { ctrl: false, alt: false, shift: false };
    for (const [code, down] of [['ControlLeft', true], ['ShiftLeft', true], ['ControlLeft', false], ['AltLeft', true], ['ShiftLeft', false], ['AltLeft', false]] as const) mock.hostKey(code, down, m);
    expect(seen).toEqual([{ modifiers: ['lctrl', 'lshift'], key: '' }]);
  });
});

describe('overlap banner', () => {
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
  it('says "also fires" for load-time overlap and "in use" for an OS refusal', () => {
    store.state = { ...store.state!, hotkey_failures: [
      { kind: 'script', scriptId: 's4', name: 'Collect loot', field: 'toggle_hotkey', hotkey: chord(['lctrl', 'lshift']), display: 'lctrl + lshift', code: 'HOTKEY_CONFLICT', reason: 'overlap', also: { kind: 'app', field: 'global_hotkey', display: 'ctrl + shift' } },
      { kind: 'app', field: 'global_hotkey', hotkey: chord(['ctrl', 'shift']), display: 'ctrl + shift', code: 'HOTKEY_CONFLICT', reason: 'overlap', also: { kind: 'script', scriptId: 's4', name: 'Collect loot', field: 'toggle_hotkey', display: 'lctrl + lshift' } },
      { kind: 'app', field: 'overlay_hotkey', hotkey: { modifiers: ['win'], key: 'o' }, display: 'win + o', code: 'HOTKEY_REGISTER_FAILED' },
    ] as never };
    flushSync();
    const t = host.querySelector('[data-testid="hotkey-failures"]')!.textContent!;
    expect(t).toContain('Script “Collect loot”: Toggle hotkey lctrl + lshift also fires Global hotkey ctrl + shift.');
    expect(t).toContain('Global hotkey ctrl + shift also fires script “Collect loot” Toggle hotkey lctrl + lshift.');
    expect(t).toContain('Overlay hotkey win + o is in use by another app');
    expect(t).not.toContain('Collect loot”: Toggle hotkey lctrl + lshift is in use');
  });
});

describe('chord hook failure banner', () => {
  it('renders the paused message in en and vi, not "in use"', async () => {
    vi.useFakeTimers();
    const host = document.createElement('div'); document.body.replaceChildren(host);
    const store = new AppStore(createClient(new MockBackend(defaultSeed())));
    const init = store.init();
    const cmp = mount(App, { target: host, props: { store, copy: async () => {} } });
    await vi.advanceTimersByTimeAsync(60_000); await init;
    store.state = { ...store.state!, hotkey_failures: [{ kind: 'app', field: 'chord_hook', hotkey: null, display: '', code: 'HOTKEY_REGISTER_FAILED', reason: 'chord_hook_unavailable' }] as never };
    flushSync();
    const el = () => host.querySelector('[data-testid="hotkey-failures"]')!.textContent!;
    expect(el()).toContain('Modifier-only hotkeys are paused: the keyboard hook is unavailable; retrying.');
    expect(el()).not.toContain('in use by another app');
    i18n.set('vi'); flushSync();
    expect(el()).toContain('tạm dừng');
    unmount(cmp); vi.useRealTimers();
  });
});

describe('Vietnamese', () => {
  it('has translated overlap and advisory text', async () => {
    i18n.set('vi');
    const { t } = await import('./i18n');
    expect(t('hotkey.layoutAdvisory', { gesture: 'Ctrl+Shift' })).toContain('Windows cũng dùng Ctrl+Shift');
    expect(t('hotkey.reasonWinDisabled')).toContain('Win');
    expect(t('main.hotkeyOverlapApp', { field: 'A', hotkey: 'b', other: 'c' })).toContain('cũng kích hoạt c');
  });
});
