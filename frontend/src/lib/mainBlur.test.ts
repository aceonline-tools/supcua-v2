import { describe, expect, it } from 'vitest';
import { mount, tick, unmount } from 'svelte';
import App from '../App.svelte';
import { createClient } from '../api/client';
import { MockHub } from '../api/mockHub';
import { AppStore } from './store.svelte';

async function setup() {
  const hub = new MockHub({ createEditorWindow() {}, destroyEditorWindow() {} });
  const store = new AppStore(createClient(hub.transport('main')));
  await store.init();
  const target = document.createElement('div');
  document.body.append(target);
  const app = mount(App, { target, props: { store, copy: async () => {} } });
  const result = await store.api.call('editor.openWindow', { id: 's1' });
  const ed = createClient(hub.transport('editor', result.gen));
  const session = await ed.call('editor.open', { id: null });
  await tick();
  return { hub, store, target, app, ed, session };
}

describe('main content blur follows native modality', () => {
  for (const path of ['save', 'discard', 'close', 'error-recovery', 'session-closed', 'editor-renderer-reset', 'shutdown'] as const) {
    it(`opens blurred and clears on ${path}`, async () => {
      const s = await setup();
      try {
        expect(s.store.mainEnabled).toBe(false);
        expect(s.target.querySelector('.main-content')?.classList.contains('editor-blocked')).toBe(true);
        if (path === 'error-recovery' || path === 'editor-renderer-reset') s.hub.failWindow('renderer', 'test recovery');
        else {
          if (path === 'save') await s.ed.call('editor.save', { sessionId: s.session.sessionId, script: s.session.script });
          if (path === 'close' || path === 'shutdown') s.hub.hostCloseRequest();
          await s.ed.call('editor.closeDecision', { sessionId: s.session.sessionId, decision: path === 'save' ? 'saved' : 'discard' });
        }
        await tick();
        expect(s.store.mainEnabled).toBe(true);
        expect(s.target.querySelector('.editor-blocked')).toBeNull();
      } finally { s.store.dispose(); await unmount(s.app); s.target.remove(); }
    });
  }
  it('restores disabled state when main attaches/reloads during an editor session', async () => {
    const s = await setup();
    try {
      const reloaded = new AppStore(createClient(s.hub.transport('main')));
      await reloaded.init();
      expect(reloaded.mainEnabled).toBe(false);
      s.hub.failWindow('renderer', 'recovery');
      expect(reloaded.mainEnabled).toBe(true);
      reloaded.dispose();
    } finally { s.store.dispose(); await unmount(s.app); s.target.remove(); }
  });
  it('ignores hotkey-gate and editor-only signals in the editor window', async () => {
    const s = await setup();
    try {
      const editor = new AppStore(s.ed, 'editor');
      await editor.init();
      expect(editor.mainEnabled).toBe(true);
      s.hub.backend.push('state', { ...await s.store.api.call('state.get'), editor_open: false });
      expect(s.store.mainEnabled).toBe(false);
      s.hub.failWindow('renderer', 'recovery');
      editor.dispose();
    } finally { s.store.dispose(); await unmount(s.app); s.target.remove(); }
  });
});
