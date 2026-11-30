import { it, expect } from 'vitest';
import { ApiError } from '../api/client';
import type { ApiErrorBody, Script } from '../api/types';
import { saveErrorMessage } from './saveError';
import { editorStore } from './test-editor';
import { MockBackend } from '../api/mock';
const script = { start_hotkey: { modifiers: [], key: 'up' }, stop_hotkey: { modifiers: [], key: 'down' } } as unknown as Script;
it.each([
  [{ code: 'HOTKEY_CONFLICT', field: 'stop_hotkey', conflicts: [{ scriptId: 'x', name: 'Defense', field: 'start_hotkey', hotkey: script.stop_hotkey }] }, 'Stop hotkey DOWN is already used by script “Defense”'],
  [{ code: 'HOTKEY_INVALID', field: 'start_hotkey' }, 'Start hotkey UP cannot be used'],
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
    override async call(method: string, params: unknown): Promise<unknown> {
      if (method === 'editor.save') throw new ApiError({ code: 'HOTKEY_CONFLICT', field: 'stop_hotkey', message: 'conflict', conflicts: [{ scriptId: 'other', name: 'Other', field: 'toggle_hotkey', hotkey: { modifiers: [], key: 'down' } }] });
      return super.call(method, params);
    }
  }
  const app = await editorStore(new ConflictBackend(), 's3');
  app.editor.markDirty();
  app.editor.saveError = 'Previous save error';
  const closing = app.editor.guard();
  await new Promise(resolve => setTimeout(resolve, 0));
  expect(app.editor.conflicts).toHaveLength(1);
  expect(app.editor.saveError).toBeNull();
  app.editor.resolveConflict(false);
  await closing;
  expect(app.editor.saveError).toBeNull();
});
