import { it, expect, vi } from 'vitest';
import { i18n } from '../i18n';
import { ApiError } from '../api/client';
import type { ApiErrorBody, Script } from '../api/types';
import { saveErrorMessage } from './saveError';
import { editorStore } from './test-editor';
import { MockBackend } from '../api/mock';
const script = { start_hotkey: { modifiers: [], key: 'up' }, stop_hotkey: { modifiers: [], key: 'down' } } as unknown as Script;
it.each([
  [{ code: 'HOTKEY_CONFLICT', field: 'stop_hotkey', conflicts: [{ scriptId: 'x', name: 'Defense', field: 'start_hotkey', hotkey: script.stop_hotkey }] }, 'Stop hotkey down is already used by script “Defense”'],
  [{ code: 'HOTKEY_INVALID', field: 'start_hotkey' }, 'Start hotkey up cannot be used'],
  [{ code: 'SAVE_FAILED', field: 'script_file' }, 'Script file could not be written. Check free disk space and folder permissions'],
  [{ code: 'NAME_EMPTY' }, 'Script name is required'],
  [{ code: 'NAME_TAKEN' }, 'Script name is already used'],
  [{ code: 'BAD_REQUEST' }, 'Script settings contain an unsupported value'],
  [{ code: 'EDITOR_CLOSED' }, 'Script editor session has closed'],
  [{ code: 'SHUTTING_DOWN' }, 'Script could not be saved while the app is closing'],
  [{ code: 'INTERNAL' }, 'Script could not be saved because the app encountered an error'],
] as [Partial<ApiErrorBody>, string][])('explains %s with a field', (body, expected) => {
  const message = saveErrorMessage(new ApiError({ ...body, message: 'unrelated server text' } as ApiErrorBody), script);
  expect(message).toContain(expected);
  expect(message).not.toContain('unrelated server text');
});
it('explains a missing reply', () => expect(saveErrorMessage(new Error(), script)).toContain('the app did not respond'));
it('uses exactly the toast reason in the close dialog', async () => {
  const mock = new MockBackend();
  const app = await editorStore(mock, 's3');
  mock.failSaveFor.add('s3');
  app.editor.markDirty();
  const closing = app.editor.guard();
  await new Promise(resolve => setTimeout(resolve, 0));
  expect(app.editor.saveError).toContain('Script file could not be written');
  expect(app.editor.discardPrompt).toBe(app.editor.saveError);
  app.editor.keepEditing();
  await closing;

});
it('leaves conflicts to the dialog without a duplicate toast', async () => {
  class ConflictBackend extends MockBackend {
    conflict = false;
    override async call(method: string, params: unknown): Promise<unknown> {
      if (method === 'editor.save' && !this.conflict) throw new ApiError({ code: 'SAVE_FAILED', message: 'disk failed' });
      if (method === 'editor.save') throw new ApiError({ code: 'HOTKEY_CONFLICT', field: 'stop_hotkey', message: 'conflict', conflicts: [{ scriptId: 'other', name: 'Other', field: 'toggle_hotkey', hotkey: { modifiers: [], key: 'down' } }] });
      return super.call(method, params);
    }
  }
  const mock = new ConflictBackend();
  const app = await editorStore(mock, 's3');
  app.editor.markDirty();
  const failed = app.editor.guard();
  await vi.waitFor(() => expect(app.editor.saveError).not.toBeNull());
  app.editor.keepEditing();
  await failed;
  mock.conflict = true;
  const closing = app.editor.guard();
  await new Promise(resolve => setTimeout(resolve, 0));
  expect(app.editor.conflicts).toHaveLength(1);
  expect(app.editor.saveError).toBeNull();
  app.editor.resolveConflict(false);
  await closing;
  expect(app.editor.saveError).toBeNull();
});

it.each(['en', 'vi'] as const)('keeps toast and close-dialog save reasons identical in %s', async (lang) => {
  i18n.set(lang);
  try {
    const mock = new MockBackend();
    const app = await editorStore(mock, 's3');
    i18n.set(lang); // The mock initializes settings in English.
    mock.failSaveFor.add('s3');
    app.editor.markDirty();
    const closing = app.editor.guard();
    await new Promise(resolve => setTimeout(resolve, 0));
    expect(app.editor.saveError).toBe(saveErrorMessage(new ApiError({ code: 'SAVE_FAILED', message: 'ignored' }), app.editor.script!));
    expect(app.editor.discardPrompt).toBe(app.editor.saveError);
    expect(app.editor.saveError).toContain(lang === 'vi' ? 'Không thể ghi tệp kịch bản' : 'Script file could not be written');
    app.editor.keepEditing();
    await closing;
  } finally {
    i18n.set('en');
  }
});

it('translates matched fields and every shared save-reason branch without backend text', () => {
  i18n.set('vi');
  try {
    const cases = [
      ['HOTKEY_INVALID', 'Hotkey bắt đầu up không dùng được'],
      ['HOTKEY_CONFLICT', 'Hotkey bắt đầu đã được sử dụng'],
      ['NAME_EMPTY', 'Kịch bản phải có tên'],
      ['NAME_TAKEN', 'Tên kịch bản đã được sử dụng'],
      ['SAVE_FAILED', 'Không thể ghi tệp kịch bản'],
      ['BAD_REQUEST', 'Cài đặt kịch bản chứa giá trị không được hỗ trợ'],
      ['SESSION_CLOSING', 'Phiên soạn thảo kịch bản đã đóng'],
      ['EDITOR_CLOSED', 'Phiên soạn thảo kịch bản đã đóng'],
      ['STALE_GEN', 'Phiên soạn thảo kịch bản đã đóng'],
      ['SHUTTING_DOWN', 'Không thể lưu kịch bản khi ứng dụng đang đóng'],
      ['INTERNAL', 'Không thể lưu kịch bản vì ứng dụng gặp lỗi'],
    ] as const;
    for (const [code, expected] of cases) {
      expect(saveErrorMessage(new ApiError({ code, field: 'start_hotkey', message: 'unrelated server text' }), script)).toContain(expected);
    }
    const conflict = new ApiError({ code: 'HOTKEY_CONFLICT', field: 'stop_hotkey', message: 'ignored', conflicts: [{ scriptId: 'x', name: 'Defense {name}', field: 'start_hotkey', hotkey: script.stop_hotkey! }] });
    expect(saveErrorMessage(conflict, script)).toBe('Hotkey dừng down đã được kịch bản “Defense {name}” sử dụng. Hãy chọn hotkey khác hoặc thay thế hotkey đó.');
    expect(saveErrorMessage(new Error(), script)).toBe('Không thể lưu kịch bản: ứng dụng không phản hồi. Hãy thử lại.');
  } finally {
    i18n.set('en');
  }
});

it.each(['en', 'vi'] as const)('keeps no-hotkey round-trips structural and mock descriptions English in %s', async lang => {
  const { formatHotkey, parseHotkey } = await import('./format');
  const { describeKeyPress } = await import('./keySequence');
  i18n.set(lang);
  try {
    expect(parseHotkey(formatHotkey(null))).toBeNull();
    expect(parseHotkey('(none)')).toBeNull();
    expect(describeKeyPress({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }] })).toBe('Key Press: ctrl+a');
  } finally { i18n.set('en'); }
});
