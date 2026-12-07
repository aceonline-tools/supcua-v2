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
const saved = () => mock.calls.filter((c) => c.method === 'settings.setEditorDefaults').map((c) => c.params);
async function select(action: object) { store.editor.script!.actions[3] = action as never; store.editor.selectAction(3); await settle(); }

beforeEach(async () => {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mock = new MockBackend();
  store = await editorStore(mock, 's3');
  mount(EditorScreen, { target: host, props: { store } });
  await settle();
});

describe('remembered defaults apply to new actions only', () => {
  it('selecting an existing one-stroke chord without key_delay_ms leaves it byte-identical', async () => {
    store.editor.rememberKeyDelay(200);
    await settle();
    const chord = { type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }] };
    store.editor.script!.actions[3] = structuredClone(chord) as never;
    store.editor.dirty = false;
    store.editor.selectAction(3);
    await settle();
    expect(JSON.stringify($state_snapshot(store.editor.script!.actions[3]))).toBe(JSON.stringify(chord));
    expect(store.editor.dirty).toBe(false);
    expect(q<HTMLInputElement>('.ea-inline input[type=number]').value).toBe('50');
  });

  it('a row added in this session starts from the remembered delay', async () => {
    store.editor.rememberKeyDelay(200);
    await store.editor.insert({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }] });
    await settle();
    expect(q<HTMLInputElement>('.ea-inline input[type=number]').value).toBe('200');
  });

  it('editing the visible delay of a one-plain-key row is remembered without adding fields to the action', async () => {
    await select({ type: 'key_press', key: 'q' });
    const input = q<HTMLInputElement>('.ea-inline input[type=number]');
    input.value = '120';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new Event('change', { bubbles: true }));
    await settle();
    expect(saved()).toEqual([{ key_delay_ms: 120 }]);
    expect($state_snapshot(store.editor.script!.actions[3])).toEqual({ type: 'key_press', key: 'q' });
  });

  it('an invalid delay is not remembered', async () => {
    await select({ type: 'key_press', key: 'q' });
    const input = q<HTMLInputElement>('.ea-inline input[type=number]');
    for (const v of ['9999', '', '-1']) { input.value = v; input.dispatchEvent(new Event('input', { bubbles: true })); input.dispatchEvent(new Event('change', { bubbles: true })); await settle(); }
    expect(saved()).toEqual([]);
  });

  it('a stored uppercase key is displayed lowercase while the data stays as stored', async () => {
    await select({ type: 'key_down', key: 'A' });
    expect(q('.ea-inline .kc-val kbd').textContent).toBe('a');
    expect($state_snapshot(store.editor.script!.actions[3])).toEqual({ type: 'key_down', key: 'A' });
  });
});

describe('a 0 ms between-keys delay is kept', () => {
  const multi = () => ({ type: 'key_press', keys: [{ key: 'b' }, { key: 'b' }, { key: 'enter' }, { key: 'i' }] });
  async function setDelay(v: string) {
    const input = q<HTMLInputElement>('.ea-inline input[type=number]');
    input.focus();
    input.value = v;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await settle();
    input.dispatchEvent(new Event('change', { bubbles: true }));
    await settle();
    input.blur();
    await settle();
  }

  it.each([[{}], [{ key_delay_ms: 50 }]])('stays 0 in the store and the collapsed row after blur (%j)', async (extra) => {
    await select({ ...multi(), ...extra });
    await setDelay('0');
    expect($state_snapshot(store.editor.script!.actions[3]).key_delay_ms).toBe(0);
    expect(q<HTMLInputElement>('.ea-inline input[type=number]').value).toBe('0');
    store.editor.selectAction(0);
    await settle();
    expect($state_snapshot(store.editor.script!.actions[3]).key_delay_ms).toBe(0);
    const suffixes = [...host.querySelectorAll('.ea-view .ea-dgrp:not(.off) .ea-numv')].map((n) => n.textContent ?? '');
    expect(suffixes).toHaveLength(1);
    expect(suffixes[0]).toBe('0');
    expect(suffixes[0]).not.toMatch(/50/);
  });

  it('survives save and reopen of the editor', async () => {
    await select(multi());
    await setDelay('0');
    await store.editor.guard();
    await settle();
    expect(mock.calls.some((c) => c.method === 'editor.save')).toBe(true);
    expect(store.editor.defaults.key_delay_ms).toBe(0);
    const reopened = await editorStore(mock, 's3');
    const action = reopened.editor.script!.actions[3] as { key_delay_ms?: number };
    expect(action.key_delay_ms).toBe(0);
  });
});

const $state_snapshot = (v: unknown) => JSON.parse(JSON.stringify(v));
