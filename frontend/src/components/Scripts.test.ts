import { beforeEach, describe, expect, it } from 'vitest';
import { flushSync, mount } from 'svelte';
import { createClient } from '../api/client';
import { MockBackend } from '../api/mock';
import { AppStore } from '../lib/store.svelte';
import Scripts from './Scripts.svelte';
import { t } from '../i18n';

let mock: MockBackend;
let store: AppStore;
let host: HTMLElement;
const count = (m: string) => mock.calls.filter((c) => c.method === m).length;
const settle = async () => { await Promise.resolve(); await Promise.resolve(); flushSync(); };
beforeEach(async () => {
  mock = new MockBackend();
  store = new AppStore(createClient(mock));
  await store.init();
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mount(Scripts, { target: host, props: { store } });
  flushSync();
  mock.calls.length = 0;
});

describe('script-list switches', () => {
  it('toggles a script once without selecting its row and exposes its state', async () => {
    const sw = host.querySelector<HTMLButtonElement>('[data-testid=script-enable] [role=switch]')!;
    const selected = store.selectedId;
    const initial = sw.getAttribute('aria-checked');
    expect(sw.getAttribute('aria-label')).toContain(store.scripts[0].name);
    sw.click(); await settle();
    expect(count('scripts.setEnabled')).toBe(1);
    expect(sw.getAttribute('aria-checked')).not.toBe(initial);
    expect(store.selectedId).toBe(selected);
  });
  it('clicking the name selects the row without toggling it', async () => {
    host.querySelector<HTMLElement>('.tr.row .name')!.click(); await settle();
    expect(store.selectedId).not.toBeNull();
    expect(count('scripts.setEnabled')).toBe(0);
  });
  it('toggles the whole group once through the group switch', async () => {
    host.querySelector<HTMLButtonElement>('[data-testid=group-enable] [role=switch]')!.click(); await settle();
    expect(count('scripts.setGroupEnabled')).toBe(1);
    expect(count('scripts.setEnabled')).toBe(0);
  });
  it('retains a partial-state cue and announces the enabled count for mixed groups', async () => {
    const grouped = store.scripts.filter(s => s.group === store.scripts.find(s => s.group)!.group);
    grouped.forEach((s, i) => { s.enabled = i === 0; });
    flushSync();
    const group = host.querySelector('[data-testid=group-enable].mixed');
    expect(group).not.toBeNull();
    expect(group!.querySelector('[role=switch]')!.getAttribute('aria-label')).toBe(
      t('main.enableAllIn', { name: grouped[0].group! }) + ' (' + t('main.summary', { n: grouped.length, enabled: 1 }) + ')',
    );
  });
});
