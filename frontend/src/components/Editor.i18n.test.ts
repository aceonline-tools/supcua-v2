import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { MockBackend } from '../api/mock';
import { editorStore } from '../lib/test-editor';
import type { AppStore } from '../lib/store.svelte';
import { describeEditorAction } from '../lib/format';
import { i18n } from '../i18n';
import { catalog } from '../i18n/catalog';
import { validateCatalog } from '../i18n/lint';
import { validateSequence } from '../lib/keySequence';
import EditorApp from './EditorApp.svelte';
let app: ReturnType<typeof mount>;
let store: AppStore;
let mock: MockBackend;
let host: HTMLDivElement;
beforeEach(async () => {
  i18n.set('en'); mock = new MockBackend(); store = await editorStore(mock, 's3');
  host = document.createElement('div'); document.body.replaceChildren(host);
  app = mount(EditorApp, { target: host, props: { store } }); flushSync();
});
afterEach(() => { unmount(app); store.dispose(); i18n.set('en'); });
it('handles settings.changed without replacing draft, focus or selection', async () => {
  const input = host.querySelector<HTMLInputElement>('#ed-name')!;
  input.value = 'Draft Tiếng Việt'; input.dispatchEvent(new Event('input', { bubbles: true }));
  input.focus(); input.setSelectionRange(6, 11);
  const script = store.editor.script;
  const writes = mock.calls.filter(c => c.method === 'editor.save').length;
  await mock.call('settings.update', { patch: { language: 'vi' } });
  mock.push('settings.changed', { fields: ['language'], language: 'vi' }); flushSync();
  expect(host.querySelector('h1')?.textContent).toBe('Sửa script');
  expect(host.querySelector('#ed-name')).toBe(input);
  expect(document.activeElement).toBe(input);
  expect([input.selectionStart, input.selectionEnd]).toEqual([6, 11]);
  expect(input.value).toBe('Draft Tiếng Việt'); expect(store.editor.script).toBe(script);
  expect(store.editor.dirty).toBe(true);
  expect(mock.calls.filter(c => c.method === 'editor.save').length).toBe(writes);
});
it('re-renders retained raw JSON and save/close errors without another save', async () => {
  await store.editor.openRaw(); await store.editor.applyRaw('invalid'); flushSync();
  expect(host.querySelector('.err')?.textContent).toBe('Invalid JSON');
  i18n.set('vi'); flushSync(); expect(host.querySelector('.err')?.textContent).toBe('JSON không hợp lệ');
  store.editor.closeRaw(); mock.failSaveFor.add('s3'); store.editor.markDirty();
  const closing = store.editor.guard();
  await vi.waitFor(() => expect(store.editor.discardPrompt).not.toBeNull());
  const saves = mock.calls.filter(c => c.method === 'editor.save').length;
  const viReason = store.editor.saveError;
  i18n.set('en'); flushSync();
  expect(store.editor.saveError).not.toBe(viReason);
  expect(store.editor.discardPrompt).toBe(store.editor.saveError);
  expect(host.querySelector('.save-reason')?.textContent).toBe(host.querySelector('.dialog-body p')?.textContent);
  expect(mock.calls.filter(c => c.method === 'editor.save').length).toBe(saves);
  store.editor.keepEditing(); await closing;
});
it('covers every action, loop end, found-position, sequences and validation branches', () => {
  const actions = store.editor.catalog.map(spec => ({ type: spec.type, x: 2, y: 3, key: 'a', ms: 100, count: 2, timeout_ms: 500, then: [], else: [] }));
  actions.push({ ...actions[0], type: 'loop_end' }, { ...actions[0], type: 'loop', count: 0 });
  for (const action of actions) {
    const en = describeEditorAction(action); i18n.set('vi'); const label = describeEditorAction(action); i18n.set('en');
    expect(label, action.type).not.toBe(en); expect(label).not.toBe(action.type);
  }
  i18n.set('vi');
  expect(describeEditorAction({ type: 'mouse_move', source: 'found' })).toContain('tìm được');
  expect(describeEditorAction({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }, { key: 'b' }] })).toBe('Nhấn phím: ctrl+a → b');
  expect(validateSequence([], NaN)).toEqual({ keys: 'Thêm ít nhất một phím.', delay: 'Thời gian chờ phải là số nguyên từ 0 đến 5000 ms.' });
  expect(validateSequence(Array.from({ length: 33 }, () => ({ key: 'a' })), 0).keys).toBe('Tối đa 32 phím.');
  expect(validateSequence([{ key: 'unknown-key' }], 0).keys).toBe('Tên phím không hợp lệ.');
});
it('rejects a removed Vietnamese editor key (negative proof)', () => {
  const broken = structuredClone(catalog); delete (broken['editor.saveTitle'] as Partial<typeof broken[string]>).vi;
  expect(validateCatalog(broken).problems.some(p => p.includes('editor.saveTitle'))).toBe(true);
});
