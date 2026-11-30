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
  for (const path of ['save', 'discard', 'error-recovery'] as const) {
    it(`opens blurred and clears on ${path}`, async () => {
      const s = await setup();
      try {
        expect(s.store.mainEnabled).toBe(false);
        expect(s.target.querySelector('.main-content')?.classList.contains('editor-blocked')).toBe(true);
        if (path === 'error-recovery') s.hub.failWindow('renderer', 'test recovery');
        else {
          if (path === 'save') await s.ed.call('editor.save', { sessionId: s.session.sessionId, script: s.session.script });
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
  it('starts boot without waiting for the earlier modality reply', async () => {
    const s = await setup();
    let reloaded: AppStore | undefined;
    let releaseSync!: () => void;
    let syncReplied = false;
    const syncReply = new Promise<void>(resolve => { releaseSync = resolve; });
    let enterBoot!: () => void;
    const entered = new Promise<void>(resolve => { enterBoot = resolve; });
    let releaseBoot!: (boot: unknown) => void;
    const boot = new Promise<unknown>(resolve => { releaseBoot = resolve; });
    const transport = s.hub.transport('main');
    const calls: string[] = [];
    try {
      reloaded = new AppStore(createClient({
        subscribe: transport.subscribe,
        async call(method, params) {
          calls.push(method);
          if (method === 'main.syncEnabled') {
            await transport.call(method, params);
            await syncReply;
            syncReplied = true;
            return {};
          }
          if (method === 'app.getBootState') { enterBoot(); return boot; }
          return transport.call(method, params);
        },
      }));
      const initialized = reloaded.init();
      await entered;
      expect(calls.slice(0, 2)).toEqual(['main.syncEnabled', 'app.getBootState']);
      expect(syncReplied).toBe(false);
      expect(reloaded.mainEnabled).toBe(false);
      expect(calls).not.toContain('app.ready');
      releaseBoot(await s.store.api.call('app.getBootState'));
      await initialized;
      expect(calls.at(-1)).toBe('app.ready');
      expect(calls.filter(m => m === 'app.ready')).toHaveLength(1);
      expect(syncReplied).toBe(false);
    } finally { releaseSync(); reloaded?.dispose(); s.hub.failWindow('renderer', 'cleanup'); s.store.dispose(); await unmount(s.app); s.target.remove(); }
  });
  it('a rejected modality sync does not stop boot or app.ready', async () => {
    const s = await setup();
    let reloaded: AppStore | undefined;
    const calls: string[] = [];
    const transport = s.hub.transport('main');
    try {
      reloaded = new AppStore(createClient({
        subscribe: transport.subscribe,
        async call(method, params) {
          calls.push(method);
          if (method === 'main.syncEnabled') throw new Error('test sync failure');
          return transport.call(method, params);
        },
      }));
      await reloaded.init();
      expect(calls.slice(0, 2)).toEqual(['main.syncEnabled', 'app.getBootState']);
      expect(calls.at(-1)).toBe('app.ready');
      expect(calls.filter(m => m === 'app.ready')).toHaveLength(1);
      expect(reloaded.loaded).toBe(true);
      expect(reloaded.error).toBeNull();
    } finally { reloaded?.dispose(); s.hub.failWindow('renderer', 'cleanup'); s.store.dispose(); await unmount(s.app); s.target.remove(); }
  });
  for (const failedMethod of ['app.getBootState', 'state.get', 'scripts.list', 'settings.get']) {
    it(`resyncs native modality after reload when ${failedMethod} fails`, async () => {
      const s = await setup();
      let reloaded: AppStore | undefined;
      try {
        const transport = s.hub.transport('main');
        const calls: string[] = [];
        reloaded = new AppStore(createClient({
          subscribe: transport.subscribe,
          async call(method, params) {
            calls.push(method);
            if (method === failedMethod) throw new Error('test initialization failure');
            return transport.call(method, params);
          },
        }));
        await reloaded.init();
        expect(reloaded.error).not.toBeNull();
        expect(reloaded.loaded).toBe(true);
        expect(calls[0]).toBe('main.syncEnabled');
        expect(calls.filter(m => m === 'main.syncEnabled')).toHaveLength(1);
        expect(calls).not.toContain('app.ready');
        expect(reloaded.mainEnabled).toBe(false);
        s.hub.failWindow('renderer', 'recovery');
        expect(reloaded.mainEnabled).toBe(true);
      } finally { reloaded?.dispose(); s.store.dispose(); await unmount(s.app); s.target.remove(); }
    });
  }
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
