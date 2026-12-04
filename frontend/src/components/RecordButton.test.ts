import { beforeEach, describe, expect, it } from 'vitest';
import { flushSync, mount } from 'svelte';
import { MockBackend } from '../api/mock';
import type { AppStore } from '../lib/store.svelte';
import { editorStore } from '../lib/test-editor';
import EditorScreen from './EditorScreen.svelte';

let mock: MockBackend;
let store: AppStore;
let host: HTMLElement;
const settle = async () => { for (let i = 0; i < 8; i++) await Promise.resolve(); flushSync(); };
const q = <T extends HTMLElement>(sel: string) => host.querySelector<T>(sel)!;
const click = async (el: HTMLElement) => { el.click(); await settle(); };
const shown = (btn: HTMLElement) => btn.querySelector('.rec-lbl > span:not(.off)')?.textContent;
const both = (btn: HTMLElement) => [...btn.querySelectorAll('.rec-lbl > span')].map((s) => s.textContent);
const recBtn = () => q<HTMLButtonElement>('.ea-rec');
const stat = () => q('.ea-recstat');
const statVisible = () => !stat().classList.contains('off');
const chips = () => q<HTMLInputElement>('input[aria-label="Key sequence"]').value.split(' → ').filter(Boolean);
const cid = () => mock.currentCaptureId;
const keyBtn = () => q<HTMLButtonElement>('.ea-inline .kc .hk-rec-btn');
const hotkeyBtn = () => q<HTMLButtonElement>('button[data-testid="editor-hotkey-toggle"]');
async function open(action: object) { store.editor.script!.actions[3] = action as never; store.editor.selectAction(3); await settle(); }

beforeEach(async () => {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mock = new MockBackend();
  store = await editorStore(mock, 's3');
  mount(EditorScreen, { target: host, props: { store } });
  await settle();
});

describe('key-press Record / Save / status', () => {
  const row = { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 50 };

  it('idle: Record button, status reserved but hidden; both Record and Save labels share the button', async () => {
    await open(row);
    expect(both(recBtn())).toEqual(['Record', 'Save']);
    expect(shown(recBtn())).toBe('Record');
    expect(stat().textContent).toContain('Recording…');
    expect(statVisible()).toBe(false);
    expect(recBtn().getAttribute('aria-label')).toBe('Record keys');
  });

  it('recording: status visible, button becomes Save (same element, same slot)', async () => {
    await open(row);
    const btn = recBtn();
    await click(btn);
    expect(recBtn()).toBe(btn);
    expect(shown(btn)).toBe('Save');
    expect(statVisible()).toBe(true);
    expect(stat().getAttribute('role')).toBe('status');
    expect(btn.getAttribute('aria-label')).toBe('Save recorded keys');
  });

  it('Save stops recording and keeps the captured keys', async () => {
    await open(row);
    await click(recBtn());
    for (const key of ['c', 'd']) { mock.push('capture.key', { capture_id: cid(), key }); await settle(); }
    await click(recBtn());
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(['a', 'b', 'c', 'd']);
    expect(shown(recBtn())).toBe('Record');
    expect(statVisible()).toBe(false);
    expect((store.editor.script!.actions[3] as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b', 'c', 'd']);
  });

  it('Esc discards the recording and restores the previous keys', async () => {
    await open(row);
    await click(recBtn());
    mock.push('capture.key', { capture_id: cid(), key: 'c' }); await settle();
    expect(chips()).toEqual(['a', 'b', 'c']);
    mock.push('capture.key', { capture_id: cid(), key: 'escape' }); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(['a', 'b']);
    expect((store.editor.script!.actions[3] as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b']);
    expect(shown(recBtn())).toBe('Record');
    expect(statVisible()).toBe(false);
  });

  it('window Esc discards too, and restores a single legacy key row', async () => {
    await open({ type: 'key_press', key: 'q' });
    await click(recBtn());
    mock.push('capture.key', { capture_id: cid(), key: 'w' }); await settle();
    expect(chips()).toEqual(['q', 'w']);
    recBtn().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(store.editor.capturing).toBeNull();
    expect(store.editor.script!.actions[3]).toEqual({ type: 'key_press', key: 'q' });
  });

  it('reaching the key cap stops recording, keeps the keys and returns to idle', async () => {
    await open({ type: 'key_press', keys: Array.from({ length: 31 }, () => ({ key: 'a' })), key_delay_ms: 50 });
    await click(recBtn());
    expect(shown(recBtn())).toBe('Save');
    mock.push('capture.key', { capture_id: cid(), key: 'b' }); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toHaveLength(32);
    expect(chips()[31]).toBe('b');
    expect(shown(recBtn())).toBe('Record');
    expect(statVisible()).toBe(false);
  });
});

describe('a pointer press outside Save stops recording and keeps the keys', () => {
  const row = { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 50 };
  const press = (el: Element) => el.dispatchEvent(new Event('pointerdown', { bubbles: true }));
  const chips = () => q<HTMLInputElement>('input[aria-label="Key sequence"]').value.split(' → ').filter(Boolean);

  it('keeps the captured keys when pressing empty space or the header', async () => {
    await open(row);
    await click(recBtn());
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'c' }); await settle();
    press(q('.ea-head')); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(['a', 'b', 'c']);
    expect(shown(recBtn())).toBe('Record');
  });

  it('the pressed control still works: pressing another row stops, keeps and selects it', async () => {
    await open(row);
    await click(recBtn());
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'c' }); await settle();
    const rows = host.querySelectorAll<HTMLElement>('.action-row');
    press(rows[5]); rows[5].click(); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(store.editor.selected).toBe(5);
    expect((store.editor.script!.actions[3] as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b', 'c']);
  });

  it('with nothing captured the row keeps its previous keys', async () => {
    await open(row);
    await click(recBtn());
    press(q('.ea-toolbar')); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(['a', 'b']);
  });

  it('pressing Save itself is not treated as an outside press, and Esc still discards', async () => {
    await open(row);
    await click(recBtn());
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'c' }); await settle();
    press(recBtn());
    expect(store.editor.capturing).toBe('keys');
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'escape' }); await settle();
    expect(chips()).toEqual(['a', 'b']);
  });
});

describe('outside press during capture start races', () => {
  const row = { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 50 };
  const press = (el: Element) => el.dispatchEvent(new Event('pointerdown', { bubbles: true }));
  const chips = () => q<HTMLInputElement>('input[aria-label="Key sequence"]').value.split(' → ').filter(Boolean);
  const calls = (m: string) => mock.calls.filter((c) => c.method === m).length;
  let gates: Map<string, Promise<void>>;
  beforeEach(() => {
    gates = new Map();
    const call = mock.call.bind(mock);
    mock.call = async (m: string, p: unknown) => { const r = await call(m, p); await gates.get(m); return r; };
  });
  const hold = (m: string) => { let release!: () => void; gates.set(m, new Promise<void>((r) => (release = r))); return release; };
  const targets: [string, () => Element][] = [
    ['empty space', () => q('.ea-head')],
    ['Raw JSON', () => [...host.querySelectorAll('button')].find((b) => b.textContent?.includes('Raw JSON'))!],
    ['Close', () => [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Close')!],
  ];

  it.each(targets)('start RPC pending + press on %s: no later key is accepted, existing keys kept', async (_n, target) => {
    await open(row);
    const release = hold('capture.key.start');
    void click(recBtn());
    await settle();
    const id = mock.currentCaptureId;
    mock.push('capture.key', { capture_id: id, key: 'c' });
    press(target());
    expect(store.editor.capturing).toBeNull();
    release();
    await settle(); await settle();
    mock.push('capture.key', { capture_id: id, key: 'd' }); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(['a', 'b']);
    expect(calls('capture.stop')).toBeGreaterThan(0);
  });

  it.each(targets)('start queued behind another capture + press on %s: recording never starts', async (_n, target) => {
    await open(row);
    const release = hold('capture.hotkey.start');
    void store.editor.startCapture('toggle');
    await settle();
    void click(recBtn());
    await settle();
    expect(store.editor.capturePending()).toBe(true);
    press(target());
    release();
    await settle(); await settle(); await settle();
    expect(calls('capture.key.start')).toBe(0);
    expect(store.editor.capturing).not.toBe('keys');
    expect(chips()).toEqual(['a', 'b']);
  });
});

describe('fence regressions', () => {
  const row = { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 50 };
  const press = (el: Element) => el.dispatchEvent(new Event('pointerdown', { bubbles: true }));
  const chips = () => q<HTMLInputElement>('input[aria-label="Key sequence"]').value.split(' → ').filter(Boolean);
  let gates: Map<string, Promise<void>>;
  beforeEach(() => {
    gates = new Map();
    const call = mock.call.bind(mock);
    mock.call = async (m: string, p: unknown) => { const r = await call(m, p); await gates.get(m); return r; };
  });
  const hold = (m: string) => { let release!: () => void; gates.set(m, new Promise<void>((r) => (release = r))); return release; };
  const button = (text: string) => [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)!;

  it('an outside press leaves a queued single-key add untouched: the next key still inserts the requested action', async () => {
    await open(row);
    const release = hold('capture.hotkey.start');
    void store.editor.startCapture('toggle');
    await settle();
    void store.editor.addKeyed('key_down');
    await settle();
    expect(store.editor.pendingKey).toBe('key_down');
    const before = store.editor.script!.actions.length;
    press(q('.ea-head'));
    expect(store.editor.pendingKey).toBe('key_down');
    release();
    await settle(); await settle(); await settle();
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'q' }); await settle();
    const actions = store.editor.script!.actions;
    expect(actions.length).toBe(before + 1);
    expect(actions.some((a) => a.type === 'key_down' && a.key === 'q')).toBe(true);
    expect((actions[3] as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b']);
  });

  it('Save while the start is in flight: keys buffered afterwards are not applied', async () => {
    await open(row);
    const release = hold('capture.key.start');
    void click(recBtn());
    await settle();
    expect(shown(recBtn())).toBe('Save');
    const id = mock.currentCaptureId;
    mock.push('capture.key', { capture_id: id, key: 'c' });
    recBtn().click();
    mock.push('capture.key', { capture_id: id, key: 'd' });
    release();
    await settle(); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(['a', 'b']);
    expect(mock.calls.filter((c) => c.method === 'capture.stop').length).toBeGreaterThan(0);
  });

  it('Esc while the start is in flight restores the backup and later keys do not modify it', async () => {
    await open(row);
    const release = hold('capture.key.start');
    void click(recBtn());
    await settle();
    const id = mock.currentCaptureId;
    recBtn().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    mock.push('capture.key', { capture_id: id, key: 'c' });
    release();
    await settle(); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(['a', 'b']);
    expect((store.editor.script!.actions[3] as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b']);
  });

  it('clicking Raw JSON while recording stops, keeps the captured keys and opens the dialog', async () => {
    await open(row);
    await click(recBtn());
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'c' }); await settle();
    const raw = button('Raw JSON');
    press(raw); raw.click(); await settle(); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(store.editor.raw).not.toBeNull();
    expect((store.editor.script!.actions[3] as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b', 'c']);
  });

  it('clicking Close while recording stops the recording and keeps the captured keys', async () => {
    await open(row);
    await click(recBtn());
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'c' }); await settle();
    const close = button('Close');
    press(close); close.click(); await settle(); await settle();
    expect(store.editor.capturing).toBeNull();
    expect((store.editor.script!.actions[3] as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b', 'c']);
  });
});

describe('single-key Capture keeps first-key completion; status in the value box, Esc cancels', () => {
  it.each([
    ['Esc', async () => { mock.pushKey('escape', []); }],
    ['clicking Capture again', async () => { await click(keyBtn()); }],
    ['completion (a key is captured)', async () => { mock.pushKey('q', []); }],
  ])('row key: button label never changes; status shown while waiting; ends by %s', async (_n, stop) => {
    await open({ type: 'key_down', key: 'a' });
    expect(keyBtn().textContent).toContain('Capture');
    await click(keyBtn());
    expect(keyBtn().textContent).toContain('Capture');
    expect(keyBtn().classList.contains('capturing')).toBe(true);
    expect(q('.ea-inline .kc-val .rec-dot')).not.toBeNull();
    await stop();
    await settle();
    expect(store.editor.capturing).toBeNull();
    expect(q('.ea-inline .kc-val .rec-dot')).toBeNull();
  });

  it.each([
    ['Esc', async () => { hotkeyBtn().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); }],
    ['clicking Capture again', async () => { await click(hotkeyBtn()); }],
    ['completion (a hotkey is captured)', async () => { mock.push('capture.hotkey', { capture_id: mock.currentCaptureId, field: 'toggle', hotkey: { modifiers: [], key: 'f9' }, display: 'f9' }); }],
  ])('editor hotkey: status while waiting, ends by %s', async (_n, stop) => {
    await click(hotkeyBtn());
    expect(hotkeyBtn().closest('.kc')!.querySelector('.rec-dot')).not.toBeNull();
    await stop();
    await settle();
    expect(store.editor.capturing).toBeNull();
    expect(hotkeyBtn().closest('.kc')!.querySelector('.rec-dot')).toBeNull();
  });
});

describe('pending row ownership', () => {
  const row = { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 50 };
  const press = (el: Element) => el.dispatchEvent(new Event('pointerdown', { bubbles: true }));
  let gates: Map<string, Promise<void>>;
  beforeEach(() => {
    gates = new Map();
    const call = mock.call.bind(mock);
    mock.call = async (m: string, p: unknown) => { const r = await call(m, p); await gates.get(m); return r; };
  });
  const hold = (m: string) => { let release!: () => void; gates.set(m, new Promise<void>((r) => (release = r))); return release; };

  it('a fence for an older sequence start leaves a newer queued pending Key Down row alone', async () => {
    await open(row);
    const release = hold('capture.key.start');
    await click(recBtn());
    void store.editor.addKeyed('key_down');
    await settle();
    expect(store.editor.pendingKey).toBe('key_down');
    press(q('.ea-head'));
    await settle();
    expect(store.editor.pendingKey).toBe('key_down');
    expect(host.querySelector('.pending-row')).not.toBeNull();
    gates.delete('capture.key.start'); release();
    await settle(); await settle(); await settle();
    mock.push('capture.key', { capture_id: mock.currentCaptureId, key: 'q' }); await settle(); await settle();
    const actions = store.editor.script!.actions;
    expect(actions.some((a) => a.type === 'key_down' && a.key === 'q')).toBe(true);
    expect((actions.find((a) => a.type === 'key_press' && a.keys?.length === 2) as { keys: { key: string }[] }).keys.map((k) => k.key)).toEqual(['a', 'b']);
  });

  it('an editor reset drops the pending row so a later session cannot render it', async () => {
    await store.editor.addKeyed('key_down'); await settle();
    expect(host.querySelector('.pending-row')).not.toBeNull();
    (store.editor as unknown as { onReset(id: string): void }).onReset(store.editor.sessionId!); await settle(); await settle();
    expect(store.editor.pendingKey).toBeNull();
    expect(store.editor.pendingKeys).toEqual([]);
    expect(host.querySelector('.pending-row')).toBeNull();
  });

  it('an obsolete queued start (the session changed) drops its own pending row', async () => {
    const release = hold('capture.hotkey.start');
    void store.editor.startCapture('toggle');
    await settle();
    void store.editor.addKeyed('key_up');
    await settle();
    expect(store.editor.pendingKey).toBe('key_up');
    (store.editor as unknown as { sessionId: string }).sessionId = 'another-session';
    gates.delete('capture.hotkey.start'); release();
    await settle(); await settle(); await settle();
    expect(store.editor.pendingKey).toBeNull();
    expect(host.querySelector('.pending-row')).toBeNull();
  });

  it('a failed capture start removes the pending row that owned it', async () => {
    const call = mock.call.bind(mock);
    mock.call = async (m: string, p: unknown) => { if (m === 'capture.key.start') throw new Error('start failed'); return call(m, p); };
    await store.editor.addKeyed('key_up'); await settle(); await settle();
    expect(store.editor.pendingKey).toBeNull();
    expect(host.querySelector('.pending-row')).toBeNull();
  });
});
