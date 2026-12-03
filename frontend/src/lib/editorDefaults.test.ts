import { describe, expect, it, vi } from 'vitest';
import { MockBackend } from '../api/mock';
import { createClient } from '../api/client';
import { AppStore } from './store.svelte';
import { editorStore } from './test-editor';
import { resolveDefaults, validMs } from './editorDefaults';
import type { Action } from '../api/types';

const flush = () => new Promise((r) => setTimeout(r, 0));
const saved = (m: MockBackend) => m.calls.filter((c) => c.method === 'settings.setEditorDefaults').map((c) => c.params);

async function withRows(mock: MockBackend, rows: Action[]) {
  const store = await editorStore(mock);
  store.editor.script!.actions.splice(0, store.editor.script!.actions.length, ...rows);
  return store;
}
const edit = async (store: AppStore, i: number, next: Action) => { store.editor.syncInline(i); await store.editor.commitInline(next); await flush(); };
const reopen = async (mock: MockBackend) => { const s = await editorStore(mock); return s.editor; };

describe('validation', () => {
  it('matches the action field rules', () => {
    expect(validMs('wait_ms', 0)).toBe(false);
    expect(validMs('wait_ms', 1)).toBe(true);
    expect(validMs('wait_ms', 600_001)).toBe(false);
    expect(validMs('key_delay_ms', 0)).toBe(true);
    expect(validMs('key_delay_ms', 5001)).toBe(false);
    expect(validMs('other_ms', 0)).toBe(true);
    expect(validMs('other_ms', 1.5)).toBe(false);
    expect(validMs('other_ms', NaN)).toBe(false);
  });
  it('falls back to defaults for missing or invalid stored values', () => {
    expect(resolveDefaults(undefined)).toEqual({ wait_ms: 100, key_delay_ms: 50, other_ms: 5000 });
    expect(resolveDefaults({ wait_ms: 0, key_delay_ms: 'x', other_ms: -1 })).toEqual({ wait_ms: 100, key_delay_ms: 50, other_ms: 5000 });
    expect(resolveDefaults({ wait_ms: 7 }, { key_delay_ms: 0 })).toEqual({ wait_ms: 7, key_delay_ms: 0, other_ms: 5000 });
  });
});

describe('remembered editor ms values', () => {
  it('uses built-in defaults with nothing remembered', async () => {
    const s = await editorStore(new MockBackend());
    expect(s.editor.defaults).toEqual({ wait_ms: 100, key_delay_ms: 50, other_ms: 5000 });
  });

  it('wait: remembered after commit, survives reopen and app restart, existing actions untouched', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'delay', ms: 300 }, { type: 'delay', ms: 400 }]);
    const before = JSON.stringify(store.editor.script!.actions.slice(1));
    await edit(store, 0, { type: 'delay', ms: 250 });
    expect(saved(mock)).toEqual([{ wait_ms: 250 }]);
    expect(JSON.stringify(store.editor.script!.actions.slice(1))).toBe(before);
    expect(store.editor.defaults.wait_ms).toBe(250);
    expect((await reopen(mock)).defaults.wait_ms).toBe(250);
    const restarted = new AppStore(createClient(mock), 'editor');
    await restarted.init();
    expect(restarted.settings?.editor_defaults.wait_ms).toBe(250);
    expect(restarted.editor.defaults.wait_ms).toBe(250);
  });

  it('new Wait actions start from the remembered value', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'delay', ms: 300 }]);
    await edit(store, 0, { type: 'delay', ms: 42 });
    expect(store.editor.defaults.wait_ms).toBe(42);
  });

  it('key delay: remembered, seeds new sequences, reopen and restart', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 50 }]);
    store.editor.rememberKeyDelay(0);
    await flush();
    expect(saved(mock)).toEqual([{ key_delay_ms: 0 }]);
    expect((await reopen(mock)).defaults.key_delay_ms).toBe(0);
    const restarted = new AppStore(createClient(mock), 'editor');
    await restarted.init();
    expect(restarted.editor.defaults.key_delay_ms).toBe(0);
  });

  it('commitInline never remembers the key delay; only the explicit delay commit does', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 80 }]);
    await edit(store, 0, { type: 'key_press', keys: [{ key: 'a' }, { key: 'c' }], key_delay_ms: 90 });
    expect(saved(mock)).toEqual([]);
    store.editor.rememberKeyDelay(99999);
    store.editor.rememberKeyDelay(1.5);
    await flush();
    expect(saved(mock)).toEqual([]);
  });

  it('a failed save keeps the optimistic value for the session but logs it', async () => {
    const mock = new MockBackend();
    const store = await editorStore(mock);
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const call = mock.call.bind(mock);
    mock.call = async (m: string, p: unknown) => { if (m === 'settings.setEditorDefaults') throw new Error('disk full'); return call(m, p); };
    store.editor.rememberKeyDelay(70);
    await flush();
    expect(store.editor.defaults.key_delay_ms).toBe(70);
    expect(warn).toHaveBeenCalled();
    warn.mockRestore();
  });

  it('the mock host ignores null fields like production', async () => {
    const mock = new MockBackend();
    await mock.call('settings.setEditorDefaults', { wait_ms: 120, key_delay_ms: null });
    const st = (await mock.call('settings.get', {})) as { editor_defaults: Record<string, number> };
    expect(st.editor_defaults).toEqual({ wait_ms: 120, key_delay_ms: 50, other_ms: 5000 });
    await expect(mock.call('settings.setEditorDefaults', { key_delay_ms: null })).rejects.toMatchObject({ code: 'BAD_REQUEST' });
  });

  it('the mock host validates like production', async () => {
    const mock = new MockBackend();
    for (const bad of [{}, { wait_ms: 0 }, { key_delay_ms: 5001 }, { other_ms: 600001 }]) {
      await expect(mock.call('settings.setEditorDefaults', bad)).rejects.toMatchObject({ code: 'BAD_REQUEST' });
    }
  });

  it('other ms (image timeout): remembered, reopen and restart', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'wait_for_image', timeout_ms: 5000 }]);
    await edit(store, 0, { type: 'wait_for_image', timeout_ms: 1200 });
    expect(saved(mock)).toEqual([{ other_ms: 1200 }]);
    expect((await reopen(mock)).defaults.other_ms).toBe(1200);
  });

  it('kinds are remembered separately', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'delay', ms: 300 }, { type: 'wait_for_image', timeout_ms: 5000 }]);
    await edit(store, 0, { type: 'delay', ms: 9 });
    await edit(store, 1, { type: 'wait_for_image', timeout_ms: 77 });
    expect(store.editor.defaults).toEqual({ wait_ms: 9, key_delay_ms: 50, other_ms: 77 });
  });

  it('invalid input is never remembered', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'delay', ms: 300 }, { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 50 }, { type: 'wait_for_image', timeout_ms: 5000 }]);
    await edit(store, 0, { type: 'delay', ms: 0 });
    await edit(store, 0, { type: 'delay', ms: NaN as unknown as number });
    await edit(store, 1, { type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 99999 });
    await edit(store, 2, { type: 'wait_for_image', timeout_ms: -5 });
    expect(saved(mock)).toEqual([]);
    expect(store.editor.defaults).toEqual({ wait_ms: 100, key_delay_ms: 50, other_ms: 5000 });
  });

  it('reverting a row does not remember the reverted value', async () => {
    const mock = new MockBackend();
    const store = await withRows(mock, [{ type: 'delay', ms: 300 }]);
    await edit(store, 0, { type: 'delay', ms: 10 });
    store.editor.revertInline();
    await flush();
    expect(saved(mock)).toEqual([{ wait_ms: 10 }]);
  });
});
