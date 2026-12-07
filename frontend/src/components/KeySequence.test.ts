import { beforeEach, describe, expect, it } from 'vitest';
import { flushSync, mount } from 'svelte';
import { createClient } from '../api/client';
import { MockBackend } from '../api/mock';
import type { AppStore } from '../lib/store.svelte';
import { decisions, editorStore } from '../lib/test-editor';
import EditorScreen from './EditorScreen.svelte';
import type { KeyPressAction } from '../lib/keySequence';

let mock: MockBackend;
let store: AppStore;
let host: HTMLElement;
const settle = async () => { for (let i = 0; i < 8; i++) await Promise.resolve(); flushSync(); };
const q = <T extends HTMLElement>(sel: string) => host.querySelector<T>(sel)!;
const click = async (el: HTMLElement) => { el.click(); await settle(); };
const keyAt = (i: number) => store.editor.script!.actions[i] as KeyPressAction;
const seq = () => q<HTMLInputElement>('input[aria-label="Key sequence"]');
const delay = () => q<HTMLInputElement>('input[aria-label="Delay between keys (ms):"]');
const note = () => q('.ea-note').textContent ?? '';
const set = async (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); await settle(); };
const chips = () => seq().value.split(' → ').filter(Boolean);
const cid = () => (mock as unknown as { activeCap: { id: number } }).activeCap.id;

async function openRow(action: KeyPressAction | null) {
  if (action) store.editor.script!.actions[3] = action as never;
  store.editor.selectAction(3);
  await settle();
}

beforeEach(async () => {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mock = new MockBackend();
  store = await editorStore(mock, 's3');
  mount(EditorScreen, { target: host, props: { store } });
  await settle();
});

describe('inline key sequence editor', () => {
  it('a legacy single key shows its key and selecting the row never rewrites the action', async () => {
    await openRow(null);
    expect(chips()).toEqual(['1']);
    expect(keyAt(3)).toEqual({ type: 'key_press', key: '1' });
    store.editor.selectAction(4); await settle();
    store.editor.selectAction(3); await settle();
    expect(keyAt(3)).toEqual({ type: 'key_press', key: '1' });
  });

  it('loads a multi-key action and saves the exact contract payload when edited', async () => {
    await openRow({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl', 'shift'] }, { key: 'b' }], key_delay_ms: 80 });
    expect(chips()).toEqual(['ctrl+shift+a', 'b']);
    expect(delay().value).toBe('80');
    await set(delay(), '90');
    expect(keyAt(3)).toEqual({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl', 'shift'] }, { key: 'b' }], key_delay_ms: 90 });
  });

  it('edits by typing a sequence: a legacy action becomes the multi-key payload', async () => {
    await openRow(null);
    await set(seq(), '1 → Alt+F4 → Enter');
    expect(keyAt(3)).toEqual({ type: 'key_press', keys: [{ key: '1' }, { key: 'f4', mods: ['alt'] }, { key: 'enter' }], key_delay_ms: 50 });
    await set(seq(), 'Enter, Alt+F4');
    expect(keyAt(3)).toEqual({ type: 'key_press', keys: [{ key: 'enter' }, { key: 'f4', mods: ['alt'] }], key_delay_ms: 50 });
  });

  it('flags an unknown typed key and leaves the action untouched', async () => {
    await openRow(null);
    await set(seq(), '1, nosuchkey');
    expect(note()).toContain('Unknown key');
    expect(seq().getAttribute('aria-invalid')).toBe('true');
    expect(keyAt(3)).toEqual({ type: 'key_press', key: '1' });
  });

  it('blocks an empty list and a bad delay inline and does not save them', async () => {
    await openRow(null);
    await set(seq(), '');
    expect(note()).toContain('Add at least one key.');
    expect(keyAt(3)).toEqual({ type: 'key_press', key: '1' });
    await set(seq(), 'a');
    expect(keyAt(3)).toEqual({ type: 'key_press', key: 'a' });
    await set(seq(), 'a, b');
    const saved = JSON.stringify(keyAt(3));
    for (const v of ['5001', '-1', '', '1.5']) {
      await set(delay(), v);
      expect(note(), v).toContain('Delay must be');
      expect(JSON.stringify(keyAt(3)), v).toBe(saved);
    }
    await set(delay(), '0');
    expect(keyAt(3)).toMatchObject({ key_delay_ms: 0 });
  });

  it('caps at 32 keys: recording is disabled at the cap', async () => {
    await openRow({ type: 'key_press', keys: Array.from({ length: 32 }, () => ({ key: 'a' })), key_delay_ms: 50 });
    expect(chips()).toHaveLength(32);
    expect(q<HTMLButtonElement>('button[aria-label="Record keys"]').disabled).toBe(true);
  });

  it('records keys in order with modifiers, and Esc discards the recording', async () => {
    await openRow(null);
    const before = chips();
    await click(q('button[aria-label="Record keys"]'));
    await settle();
    expect(store.editor.capturing).toBe('keys');
    expect(note()).toContain('Recording');
    expect(mock.calls.filter((c) => c.method === 'capture.key.start')).toHaveLength(1);
    for (const key of ['ctrl', 'x', 'y']) { mock.push('capture.key', { capture_id: cid(), key }); await settle(); }
    expect(chips()).toEqual(['1', 'ctrl+x', 'y']);
    expect(store.editor.capturing).toBe('keys');
    mock.push('capture.key', { capture_id: cid(), key: 'escape' });
    await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toEqual(before);
    expect(mock.calls.some((c) => c.method === 'capture.stop')).toBe(true);
  });

  it('records modifiers from the host flags: held across keys, released between', async () => {
    await openRow(null);
    await click(q('button[aria-label="Record keys"]'));
    mock.pushKey('ctrl', ['ctrl']); await settle();
    mock.pushKey('x', ['ctrl']); await settle();
    mock.pushKey('y', ['ctrl']); await settle();
    mock.pushKey('z', []); await settle();
    expect(chips()).toEqual(['1', 'ctrl+x', 'ctrl+y', 'z']);
  });

  it('the Stop button ends recording', async () => {
    await openRow(null);
    await click(q('button[aria-label="Record keys"]'));
    await click(q('button[aria-label="Save recorded keys"]'));
    expect(store.editor.capturing).toBeNull();
  });
});

describe('existing capture behaviour is unchanged', () => {
  it('single-key capture ignores the new mods field and still ends after one key', async () => {
    await store.editor.startKeyCapture();
    await settle();
    mock.pushKey('q', ['ctrl']);
    await settle();
    expect(store.editor.builder.key).toBe('q');
    expect(store.editor.capturing).toBeNull();
  });

  it('hotkey capture still sets the hotkey and ends', async () => {
    await store.editor.startCapture('toggle');
    await settle();
    mock.push('capture.hotkey', { capture_id: mock.currentCaptureId, field: 'toggle', hotkey: { modifiers: ['ctrl'], key: 'f9' }, display: 'Ctrl + F9' });
    await settle();
    expect(store.editor.script!.toggle_hotkey).toEqual({ modifiers: ['ctrl'], key: 'f9' });
    expect(store.editor.capturing).toBeNull();
  });
});

describe('recording lifecycle and focus', () => {
  const calls = (m: string) => mock.calls.filter((c) => c.method === m).length;

  it('a start queued behind the row being deselected never leaves a live capture', async () => {
    await openRow(null);
    void store.editor.startKeyRecording();
    store.editor.selectAction(5);
    await settle();
    await settle();
    expect(store.editor.capturing).toBeNull();
    expect(calls('capture.key.start')).toBe(calls('capture.stop'));
  });

  it('deleting the row while a start is queued also cancels it', async () => {
    await openRow(null);
    void store.editor.startKeyRecording();
    await store.editor.deleteSelected();
    await settle();
    expect(store.editor.capturing).toBeNull();
    expect(calls('capture.key.start')).toBe(calls('capture.stop'));
  });

  it('Esc ends a recording', async () => {
    await openRow(null);
    await click(q('button[aria-label="Record keys"]'));
    expect(store.editor.capturing).toBe('keys');
    mock.pushKey('x', []);
    await settle();
    expect(store.editor.capturing).toBe('keys');
    mock.pushKey('escape', []);
    await settle();
    expect(store.editor.capturing).toBeNull();
    expect(calls('capture.stop')).toBe(1);
  });

  it('Enter on the selected key-press row focuses its sequence field', async () => {
    await openRow(null);
    q('.action-row.selected').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await settle();
    expect(document.activeElement).toBe(seq());
  });
});

describe('inline draft reset, recording notes and the key limit', () => {
  it('Esc restores a valid edited delay to the value from when the row was selected', async () => {
    await openRow({ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 80 });
    await set(delay(), '90');
    expect(keyAt(3).key_delay_ms).toBe(90);
    store.editor.revertInline(); await settle();
    expect(keyAt(3).key_delay_ms).toBe(80);
    expect(delay().value).toBe('80');
  });

  it('Esc restores an invalid delay text and a rejected typed sequence', async () => {
    await openRow({ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 80 });
    await set(delay(), '9999');
    expect(note()).toContain('Delay must be');
    await set(seq(), 'a, nosuchkey');
    store.editor.revertInline(); await settle();
    expect(delay().value).toBe('80');
    expect(chips()).toEqual(['a', 'b']);
    expect(seq().getAttribute('aria-invalid')).toBe('false');
    expect(note()).not.toContain('Delay must be');
    expect(keyAt(3)).toEqual({ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 80 });
  });

  it('typing more than 32 strokes is rejected: nothing commits, the limit is shown, the old action stays', async () => {
    await openRow({ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 80 });
    await set(seq(), Array.from({ length: 33 }, () => 'a').join(', '));
    expect(note()).toContain('Maximum keys reached.');
    expect(seq().getAttribute('aria-invalid')).toBe('true');
    expect(keyAt(3)).toEqual({ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 80 });
    await set(seq(), Array.from({ length: 32 }, () => 'a').join(', '));
    expect(keyAt(3).keys).toHaveLength(32);
    expect(note()).not.toContain('Maximum keys reached.');
  });

  it('a rejected recorded key shows its note visibly', async () => {
    await openRow(null);
    await click(q('button[aria-label="Record keys"]'));
    mock.pushKey('f24x', []); await settle();
    expect(note()).toMatch(/Unsupported key ignored/);
  });

  it('a key recorded past the cap is ignored, stops the recording and shows the maximum-keys note', async () => {
    await openRow({ type: 'key_press', keys: Array.from({ length: 32 }, () => ({ key: 'a' })), key_delay_ms: 50 });
    await store.editor.startKeyRecording(); await settle();
    mock.pushKey('b', []); await settle();
    expect(store.editor.capturing).toBeNull();
    expect(chips()).toHaveLength(32);
    expect(note()).toContain('Maximum keys reached.');
  });
});

describe('delay field with one key (part 5)', () => {
  it('is reserved but hidden for a single key and shown from the second key; the value is kept', async () => {
    await openRow({ type: 'key_press', keys: [{ key: 'a' }], key_delay_ms: 80 });
    const grp = () => q('.action-row.selected .ea-dgrp');
    expect(grp().classList.contains('off')).toBe(true);
    expect(delay().value).toBe('80');
    await set(seq(), 'a → b');
    expect(grp().classList.contains('off')).toBe(false);
    expect(delay().value).toBe('80');
  });

  it('a multi-key row shows its delay in the row text, even 0, and a single key shows none', async () => {
    store.editor.script!.actions[3] = { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 0 } as never;
    store.editor.script!.actions[4] = { type: 'key_press', keys: [{ key: 'a' }], key_delay_ms: 70 } as never;
    store.editor.selectAction(0); await settle();
    const rows = host.querySelectorAll('.action-row');
    expect(rows[3].querySelector('.ea-dgrp:not(.off) .ea-numv')!.textContent).toBe('0');
    expect(rows[4].querySelector('.ea-dgrp:not(.off)')).toBeNull();
  });
});
