import { afterAll, afterEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { createClient } from '../api/client';
import { MockBackend, seedFromQuery } from '../api/mock';
import { AppStore } from '../lib/store.svelte';
import App from '../App.svelte';
import EditorApp from './EditorApp.svelte';
import { editorStore } from '../lib/test-editor';
import Toggle from './Toggle.svelte';

let host: HTMLElement;
let app: ReturnType<typeof mount> | undefined;
let store: AppStore;
let total = 0;
const settle = async () => { for (let i = 0; i < 8; i++) await Promise.resolve(); flushSync(); };

async function boot(search = '') {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  store = new AppStore(createClient(new MockBackend(seedFromQuery(search))));
  await store.init();
  app = mount(App, { target: host, props: { store, copy: async () => {} } });
  await settle();
}

function expectIcons(label: string, min: number) {
  const els = Array.from(host.querySelectorAll<HTMLElement>('button, [role="button"]'));
  expect(els.length, `${label}: buttons found`).toBeGreaterThanOrEqual(min);
  const bare = els.filter((e) => !e.querySelector('svg')).map((e) => (e.getAttribute('aria-label') || e.textContent || e.className).trim().slice(0, 40));
  expect(bare, `${label}: buttons without an svg`).toEqual([]);
  total += els.length;
}

afterAll(() => { expect(total).toBeGreaterThan(100); });
afterEach(() => { if (app) unmount(app); app = undefined; });

describe('rendered buttons all contain an svg icon', () => {
  it('scripts, expanded sidebar, selected row, unsaved retry, error banner', async () => {
    await boot();
    store.select('s3'); store.unsaved['s3'] = { code: 'SAVE_FAILED' }; store.error = { code: 'INTERNAL' };
    await settle();
    expectIcons('scripts expanded', 8);
  });

  it('scripts with the sidebar collapsed', async () => {
    await boot();
    store.setSidebarCollapsed(true);
    await settle();
    expectIcons('scripts collapsed', 4);
  });

  it('delete dialog', async () => {
    await boot();
    store.select('s3'); store.requestDelete();
    await settle();
    expect(host.querySelector('[role="alertdialog"]')).not.toBeNull();
    expectIcons('delete dialog', 8);
  });

  it('update dialog', async () => {
    await boot('?mock=update');
    await settle();
    store.update = { tag: 'v9.9.9', applying: false, pct: 0, failed: null };
    await settle();
    expect(host.textContent).toContain('Update');
    expectIcons('update dialog', 6);
  });

  it('licence screen', async () => {
    await boot('?mock=license');
    expect(host.querySelector('.license')).not.toBeNull();
    expectIcons('licence', 1);
  });

  it('editor, inline editing, raw JSON, discard and conflict dialogs', async () => {
    host = document.createElement('div');
    document.body.replaceChildren(host);
    const mock = new MockBackend();
    store = await editorStore(mock, 's3');
    app = mount(EditorApp, { target: host, props: { store } });
    await settle();
    const ed = store.editor;
    expectIcons('editor', 25);
    for (let i = 0; i < ed.script!.actions.length && !ed.actionDialog; i++) { ed.selectAction(i); await settle(); }
    expect(host.querySelector('.ea-inline')).not.toBeNull();
    expectIcons('inline action editor', 25);
    const at = ed.script!.actions.findIndex((a) => a.type === 'key_press');
    ed.script!.actions[at] = { type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }, { key: 'b' }], key_delay_ms: 50 };
    ed.selectAction(at === 0 ? 1 : 0);
    await settle();
    ed.selectAction(at);
    await settle();
    expect(host.querySelector('input[aria-label="Key sequence"]')).not.toBeNull();
    expectIcons('inline key sequence', 25);
    await ed.startKeyRecording();
    await settle();
    expect(host.querySelector('button[aria-label="Save recorded keys"]')).not.toBeNull();
    expectIcons('key sequence recording', 25);
    await ed.cancelCapture();
    await settle();
    ed.openRaw();
    await settle();
    expect(host.querySelector('#raw-title')).not.toBeNull();
    expectIcons('raw dialog', 25);
    ed.closeRaw();
    mock.failSaveFor.add('s3');
    ed.markDirty();
    const closing = ed.guard();
    await vi.waitFor(() => expect(ed.discardPrompt).not.toBeNull());
    await settle();
    expect(host.querySelector('#dc-title')).not.toBeNull();
    expectIcons('discard dialog', 25);
    ed.keepEditing();
    await closing;
    ed.conflicts = [{ scriptId: 'x', name: 'Other', field: 'toggle_hotkey', hotkey: { modifiers: [], key: 'F1' } }];
    await settle();
    expect(host.querySelector('#hc-title')).not.toBeNull();
    expectIcons('conflict dialog', 25);
  });

  it('toggle switch shows a check when on and an x when off', async () => {
    for (const [on, icon] of [[true, 'check'], [false, 'x']] as const) {
      host = document.createElement('div');
      document.body.replaceChildren(host);
      const t = mount(Toggle, { target: host, props: { checked: on, label: 'L', onchange: () => {} } });
      flushSync();
      const btn = host.querySelector('button')!;
      expect(btn.getAttribute('role')).toBe('switch');
      expect(btn.getAttribute('aria-checked')).toBe(String(on));
      expect(Array.from(btn.querySelectorAll('svg')).map((s) => s.getAttribute('data-icon'))).toEqual([icon]);
      expectIcons(`toggle ${on ? 'on' : 'off'}`, 1);
      await unmount(t);
    }
  });
});
