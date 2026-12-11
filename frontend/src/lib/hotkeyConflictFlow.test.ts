import { afterEach, describe, expect, it } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { MockBackend } from '../api/mock';
import { editorStore } from './test-editor';
import ConflictDialog from '../components/ConflictDialog.svelte';
import type { Hotkey } from '../api/types';

const saves = (m: MockBackend) => m.calls.filter((c) => c.method === 'editor.save').map((c) => c.params as { overrideConflicts?: boolean });
const settle = () => new Promise((r) => setTimeout(r, 0));
let cmp: ReturnType<typeof mount> | undefined; let host: HTMLElement | undefined;
afterEach(() => { if (cmp) unmount(cmp); host?.remove(); cmp = host = undefined; });
const rctrl: Hotkey = { modifiers: [], key: 'rctrl' };

describe('real EditorStore conflict flow', () => {
  it('renders both app conflicts of separate mode (duplicate field) and never overrides them', async () => {
    const mock = new MockBackend();
    const app = await editorStore(mock, 's3');
    const sc = app.editor.script!;
    sc.hotkey_mode = 'separate'; sc.start_hotkey = rctrl; sc.stop_hotkey = rctrl;
    app.editor.markDirty();
    host = document.createElement('div'); document.body.append(host);
    cmp = mount(ConflictDialog, { target: host, props: { ed: app.editor } });
    const closing = app.editor.guard();
    await settle(); flushSync();
    expect(app.editor.conflicts!.map((c) => c.kind)).toEqual(['self', 'app', 'app']);
    expect(host.querySelectorAll('[data-conflict="app"]')).toHaveLength(2);
    expect(host.querySelectorAll('[data-conflict="self"]')).toHaveLength(1);
    expect(host.textContent).not.toContain('Yes');
    app.editor.resolveConflict(true); // even a forced "yes" must not authorise an override
    await closing;
    expect(saves(mock).some((p) => p.overrideConflicts)).toBe(false);
  });

  it('keeps two entries colliding with one other-script field', async () => {
    const mock = new MockBackend();
    const app = await editorStore(mock, 's3');
    const other = (mock as unknown as { body(id: string): { toggle_hotkey: Hotkey | null } }).body('s1').toggle_hotkey;
    expect(other).toBeTruthy();
    const sc = app.editor.script!;
    sc.hotkey_mode = 'separate'; sc.start_hotkey = other; sc.stop_hotkey = other;
    (mock as unknown as { body(id: string): { hotkey_mode: string; start_hotkey: Hotkey | null } }).body('s1').hotkey_mode = 'separate';
    (mock as unknown as { body(id: string): { start_hotkey: Hotkey | null } }).body('s1').start_hotkey = other;
    app.editor.markDirty();
    host = document.createElement('div'); document.body.append(host);
    cmp = mount(ConflictDialog, { target: host, props: { ed: app.editor } });
    const closing = app.editor.guard();
    await settle(); flushSync();
    expect(host.querySelectorAll('[data-conflict="script"]').length).toBeGreaterThanOrEqual(2);
    app.editor.resolveConflict(false);
    await closing;
  });

  it('an authorised override does not stick across a stale-save retry', async () => {
    class Racy extends MockBackend {
      bump: (() => void) | null = null;
      override async call(method: string, params: unknown): Promise<unknown> {
        if (method === 'editor.save' && (params as { overrideConflicts?: boolean }).overrideConflicts && this.bump) { const b = this.bump; this.bump = null; b(); }
        return super.call(method, params);
      }
    }
    const mock = new Racy();
    const app = await editorStore(mock, 's3');
    const other = (mock as unknown as { body(id: string): { toggle_hotkey: Hotkey | null } }).body('s1').toggle_hotkey!;
    app.editor.script!.hotkey_mode = 'toggle';
    app.editor.script!.toggle_hotkey = other;
    app.editor.markDirty();
    mock.bump = () => { app.editor.script!.toggle_hotkey = rctrl; app.editor.markDirty(); }; // edited while the override save is in flight
    const closing = app.editor.guard();
    await settle();
    expect(app.editor.conflicts).toHaveLength(1);
    app.editor.resolveConflict(true);
    await settle(); await settle(); flushSync();
    // the retry saves the new draft (now colliding with an app hotkey) WITHOUT an override and asks again
    const s = saves(mock);
    expect(s.map((p) => !!p.overrideConflicts)).toEqual([false, true, false]);
    expect(app.editor.conflicts?.[0].kind).toBe('app');
    app.editor.resolveConflict(true);
    await closing;
    expect(saves(mock).filter((p) => p.overrideConflicts)).toHaveLength(1);
  });

  it('clears the hotkey advisory when the session resets', async () => {
    const mock = new MockBackend();
    const app = await editorStore(mock, 's3');
    app.editor.hotkeyAdvisory = { hotkey: 'S', key: 'S' };
    await app.editor.open();
    (app.editor as unknown as { reset(): void }).reset();
    expect(app.editor.hotkeyAdvisory).toBeNull();
  });
});
