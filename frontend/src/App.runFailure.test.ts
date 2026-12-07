import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { createClient } from './api/client';
import { MockBackend, defaultSeed } from './api/mock';
import { i18n } from './i18n';
import { AppStore } from './lib/store.svelte';
import App from './App.svelte';

let host: HTMLElement;
let cmp: ReturnType<typeof mount> | undefined;
let store: AppStore;
const banner = () => host.querySelector('.notices .banner')?.textContent ?? '';
const fail = (code: string, detail = '') => { store.state = { ...store.state!, last_error: { script: 'Parent', code, detail } }; flushSync(); };

beforeEach(async () => {
  vi.useFakeTimers();
  host = document.createElement('div');
  document.body.replaceChildren(host);
  store = new AppStore(createClient(new MockBackend(defaultSeed())));
  const init = store.init();
  cmp = mount(App, { target: host, props: { store, copy: async () => {} } });
  await vi.advanceTimersByTimeAsync(60_000);
  await init;
});
afterEach(() => { if (cmp) unmount(cmp); cmp = undefined; i18n.set('en'); vi.useRealTimers(); });

describe('run failure notice', () => {
  it('names the script and the reason for a missing target, a cycle and a depth overflow', () => {
    expect(host.querySelector('.notices')).toBeNull();
    fail('missing_script', 'gone');
    expect(banner()).toContain('Script "Parent" stopped: a script it runs was not found.');
    fail('script_cycle', 'A → B → A');
    expect(banner()).toContain('scripts run each other in a loop (A → B → A)');
    fail('script_depth', 'A → B');
    expect(banner()).toContain('nested too deeply');
  });

  it('is localised', () => {
    i18n.set('vi');
    fail('missing_script', 'gone');
    expect(banner()).toContain('Kịch bản "Parent" đã dừng');
  });

  it('can be dismissed, and a new run (error cleared) removes it', () => {
    fail('missing_script', 'gone');
    host.querySelector<HTMLButtonElement>('.notices .banner button')!.click();
    flushSync();
    expect(host.querySelector('.notices')).toBeNull();
    store.state = { ...store.state!, last_error: undefined };
    flushSync();
    fail('missing_script', 'gone');
    expect(banner()).toContain('stopped');
    store.state = { ...store.state!, last_error: undefined };
    flushSync();
    expect(host.querySelector('.notices')).toBeNull();
  });

  it('stays dismissed across unrelated state updates', () => {
    fail('script_cycle', 'A → B → A');
    host.querySelector<HTMLButtonElement>('.notices .banner button')!.click();
    flushSync();
    store.state = { ...store.state!, last_error: { script: 'Parent', code: 'script_cycle', detail: 'A → B → A' }, mouse_locked: true };
    flushSync();
    expect(host.querySelector('.notices')).toBeNull();
  });
});
