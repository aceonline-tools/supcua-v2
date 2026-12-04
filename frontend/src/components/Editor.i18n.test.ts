import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { ApiError } from '../api/client';
import { saveErrorMessage } from '../lib/saveError';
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
  expect(host.querySelector('h1')?.textContent).toBe('Sửa kịch bản');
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
  expect(describeEditorAction({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }, { key: 'b' }] })).toBe('Nhấn phím: ctrl+a → b · cách 50 ms');
  expect(describeEditorAction({ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }], key_delay_ms: 0 })).toBe('Nhấn phím: a → b · cách 0 ms');
  expect(describeEditorAction({ type: 'key_press', keys: [{ key: 'a' }], key_delay_ms: 70 })).toBe('Nhấn phím: a');
  expect(describeEditorAction({ type: 'key_down', key: 'a' })).toBe('Giữ phím: a');
  expect(describeEditorAction({ type: 'key_up', key: 'a' })).toBe('Nhả phím: a');
  expect(catalog['editor.keyDown'].vi).toBe('Giữ phím');
  expect(catalog['editor.typeKeyDown'].vi).toBe('Giữ phím');
  expect(catalog['editor.keyUp'].vi).toBe('Nhả phím');
  expect(catalog['editor.typeKeyUp'].vi).toBe('Nhả phím');
  for (const prefix of ['action', 'button', 'type']) {
    expect(catalog[`editor.${prefix}LockKeyboard`].vi).toBe('Khóa phím');
    expect(catalog[`editor.${prefix}UnlockKeyboard`].vi).toBe('Mở khóa phím');
  }
  expect(validateSequence([], NaN)).toEqual({ keys: 'Thêm ít nhất một phím.', delay: 'Thời gian chờ phải là số nguyên từ 0 đến 5000 ms.' });
  expect(validateSequence(Array.from({ length: 33 }, () => ({ key: 'a' })), 0).keys).toBe('Tối đa 32 phím.');
  expect(validateSequence([{ key: 'unknown-key' }], 0).keys).toBe('Tên phím không hợp lệ.');
});
it('rejects a removed Vietnamese editor key (negative proof)', () => {
  const broken = structuredClone(catalog); delete (broken['editor.saveTitle'] as Partial<typeof broken[string]>).vi;
  expect(validateCatalog(broken).problems.some(p => p.includes('editor.saveTitle'))).toBe(true);
});

it.each(['en', 'vi'] as const)('retains the %s close-dialog reason after the toast is dismissed', async lang => {
  i18n.set(lang); mock.failSaveFor.add('s3'); store.editor.markDirty();
  const closing = store.editor.guard();
  await vi.waitFor(() => expect(store.editor.discardPrompt).not.toBeNull()); flushSync();
  const original = store.editor.discardPrompt;
  store.editor.saveError = null; flushSync();
  expect(store.editor.saveError).toBeNull();
  expect(store.editor.discardPrompt).toBe(original);
  expect(host.querySelector('.dialog-body p')?.textContent).toBe(original);
  i18n.set(lang === 'en' ? 'vi' : 'en'); flushSync();
  expect(store.editor.discardPrompt).not.toBe(original);
  expect(store.editor.discardPrompt).toBe(saveErrorMessage(new ApiError({ code: 'SAVE_FAILED', message: 'ignored' }), store.editor.script!));
  store.editor.keepEditing(); await closing;
});

it('memoizes Vietnamese labels across per-row reads and preserves the English array', async () => {
  // A store with no mounted screen: this test is about label memoization, not about rendering 1000 rows.
  const bare = await editorStore(new MockBackend(), 's3');
  bare.editor.script!.actions = Array.from({ length: 1000 }, () => ({ type: 'delay', ms: 1 }));
  i18n.set('vi'); const labels = bare.editor.labels;
  expect(labels).toHaveLength(1000);
  for (let row = 0; row < 1000; row++) expect(bare.editor.labels).toBe(labels);
  bare.editor.script!.actions[0].ms = 2;
  expect(bare.editor.labels[0]).toBe('Chờ: 2ms');
  expect(bare.editor.labels).not.toBe(labels);
  i18n.set('en'); const english = bare.editor.labels;
  for (let row = 0; row < 1000; row++) expect(bare.editor.labels).toBe(english);
  bare.dispose();
});

it('keeps the inline row title type-only as parameters change', async () => {
  const ed = store.editor;
  ed.script!.actions = [{ type: 'key_down', key: 'a' }]; ed.selectAction(0); flushSync(); await Promise.resolve(); flushSync();
  expect(host.querySelector('.ea-inline .ea-type')?.textContent).toBe('Key Down');
  i18n.set('vi'); flushSync(); const title = host.querySelector('.ea-inline .ea-type')?.textContent;
  expect(title).toBe('Giữ phím');
  ed.actionDialog!.action.key = 'b'; flushSync();
  expect(host.querySelector('.ea-inline .ea-type')?.textContent).toBe(title);
});

it.each(['en', 'vi'] as const)('exposes Windows self-test editor hooks in %s', async lang => {
  i18n.set(lang); flushSync();
  expect(host.querySelector('button[data-testid="editor-hotkey-toggle"]')).not.toBeNull();
  store.editor.script!.hotkey_mode = 'separate'; flushSync();
  expect(host.querySelector('button[data-testid="editor-hotkey-start"]')).not.toBeNull();
  expect(host.querySelector('button[data-testid="editor-hotkey-stop"]')).not.toBeNull();
  host.querySelector<HTMLButtonElement>('button[data-testid="editor-raw-json"]')!.click();
  await vi.waitFor(() => expect(host.querySelector('textarea[data-testid="editor-script-json"]')).not.toBeNull());
});
