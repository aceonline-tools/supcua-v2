import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { MockBackend } from '../api/mock';
import type { AppStore } from '../lib/store.svelte';
import { editorStore } from '../lib/test-editor';
import EditorScreen from './EditorScreen.svelte';

let mock: MockBackend;
let store: AppStore;
let host: HTMLElement;
let app: ReturnType<typeof mount>;
const settle = async () => { for (let i = 0; i < 6; i++) await Promise.resolve(); flushSync(); };
const rows = () => Array.from(host.querySelectorAll<HTMLElement>('.action-row'));
const picker = () => host.querySelector<HTMLSelectElement>('select.ea-scr');
const optionNames = () => Array.from(picker()!.options).map((o) => o.textContent);
const addScriptRow = async () => {
  host.querySelector<HTMLButtonElement>('button[data-menu="wait"]')!.click();
  flushSync();
  Array.from(host.querySelectorAll<HTMLButtonElement>('.ea-menu [role="menuitem"]')).find((b) => b.textContent?.trim() === 'Script')!.click();
  await settle(); await settle();
};
const refs = (id: string, to: string[]) => { store.editor.scriptList.find((s) => s.id === id)!.refs = to; flushSync(); };

beforeEach(async () => {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mock = new MockBackend();
  store = await editorStore(mock, 's3');
  app = mount(EditorScreen, { target: host, props: { store } });
  flushSync();
});
afterEach(() => { unmount(app); });

describe('Script action row', () => {
  it('is selectable from the Add Action menu and opens a focused, unset picker', async () => {
    const before = store.editor.script!.actions.length;
    await addScriptRow();
    const added = store.editor.script!.actions[before];
    expect(added).toMatchObject({ type: 'run_script', script_id: '' });
    expect(picker()).not.toBeNull();
    expect(picker()!.hasAttribute('data-first')).toBe(true);
    expect(picker()!.classList.contains('invalid')).toBe(true);
    expect(optionNames()[0]).toBe('Choose a script…');
  });

  it('lists scripts by name and excludes itself and every script that runs it', async () => {
    refs('s1', ['s3']);
    refs('s2', ['s1']);
    await addScriptRow();
    expect(optionNames()).toEqual(['Choose a script…', 'Collect loot', 'Repair cycle']);
  });

  it('stores the chosen script id, never the name, and saves it', async () => {
    await addScriptRow();
    const sel = picker()!;
    sel.value = 's4';
    sel.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(); await settle();
    const a = store.editor.script!.actions.at(-1)!;
    expect(a).toEqual({ type: 'run_script', script_id: 's4' });
    expect(store.editor.labels.at(-1)).toBe('Run Script: Collect loot');
    await store.editor.guard();
    const saved = mock.calls.filter((c) => c.method === 'editor.save').at(-1)!.params as { script: { actions: { script_id?: string }[] } };
    expect(saved.script.actions.at(-1)!.script_id).toBe('s4');
  });

  it('shows the referenced name in display mode and follows a rename', async () => {
    store.editor.script!.actions.push({ type: 'run_script', script_id: 's4' });
    store.editor.selected = -1;
    flushSync(); await settle();
    const view = () => host.querySelector<HTMLElement>('.ea-view .ea-scrv')!;
    expect(view().textContent).toBe('Collect loot');
    store.editor.scriptList.find((s) => s.id === 's4')!.name = 'Loot v2';
    flushSync();
    expect(view().textContent).toBe('Loot v2');
    expect(view().classList.contains('ea-miss')).toBe(false);
  });

  it('renders a dangling reference as a missing script, in display and in the picker', async () => {
    store.editor.script!.actions.push({ type: 'run_script', script_id: 'gone' });
    store.editor.selected = -1;
    flushSync(); await settle();
    const view = host.querySelector<HTMLElement>('.ea-view .ea-scrv')!;
    expect(view.textContent).toBe('Missing script');
    expect(view.classList.contains('ea-miss')).toBe(true);
    store.editor.selected = store.editor.script!.actions.length - 1;
    flushSync(); await settle();
    expect(picker()!.selectedOptions[0].textContent).toBe('Missing script');
    expect(picker()!.classList.contains('invalid')).toBe(false);
  });

  it('keeps the row target listed even when it became cyclic, so it is not shown as missing', async () => {
    store.editor.script!.actions.push({ type: 'run_script', script_id: 's1' });
    refs('s1', ['s3']);
    store.editor.selected = store.editor.script!.actions.length - 1;
    flushSync(); await settle();
    expect(picker()!.selectedOptions[0].textContent).toBe('Defense buff');
  });

  it('save is rejected by the mock for a cycle with the stable code', async () => {
    mock.refs.set('s1', ['s3']);
    store.editor.script!.actions.push({ type: 'run_script', script_id: 's1' });
    await expect(mock.call('editor.save', { sessionId: (store.editor as unknown as { sessionId: string }).sessionId, script: JSON.parse(JSON.stringify(store.editor.script)) })).rejects.toMatchObject({ code: 'SCRIPT_CYCLE' });
  });
});
