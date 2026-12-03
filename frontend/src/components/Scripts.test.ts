import { beforeEach, describe, expect, it } from 'vitest';
import { flushSync, mount } from 'svelte';
import { createClient } from '../api/client';
import { MockBackend } from '../api/mock';
import { AppStore } from '../lib/store.svelte';
import Scripts from './Scripts.svelte';

let mock: MockBackend;
let store: AppStore;
let host: HTMLElement;

const count = (m: string) => mock.calls.filter((c) => c.method === m).length;
const settle = async () => { await Promise.resolve(); await Promise.resolve(); flushSync(); };

beforeEach(async () => {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mock = new MockBackend();
  store = new AppStore(createClient(mock));
  await store.init();
  mount(Scripts, { target: host, props: { store } });
  flushSync();
});

describe('checkbox hit target', () => {
  it('clicking the label cell around a script checkbox toggles it once and does not select the row', async () => {
    const row = host.querySelector<HTMLElement>('.tr.row')!;
    const id = store.scripts[0].id;
    const before = store.scripts[0].enabled;
    const hit = row.querySelector<HTMLElement>('label.hit')!;
    hit.click();
    await settle();
    expect(count('scripts.setEnabled')).toBe(1);
    expect(store.scripts.find((s) => s.id === id)!.enabled).toBe(!before);
    expect(store.selectedId).toBeNull();
  });

  it('clicking the checkbox itself still toggles once without selecting', async () => {
    const cb = host.querySelector<HTMLInputElement>('.tr.row input.cb')!;
    cb.click();
    await settle();
    expect(count('scripts.setEnabled')).toBe(1);
    expect(store.selectedId).toBeNull();
  });

  it('clicking the name selects the row and does not toggle the checkbox', async () => {
    const row = host.querySelector<HTMLElement>('.tr.row')!;
    row.querySelector<HTMLElement>('.name')!.click();
    await settle();
    expect(store.selectedId).toBe(store.scripts[0].id);
    expect(count('scripts.setEnabled')).toBe(0);
  });

  it('clicking the label cell of a group checkbox toggles the whole group once', async () => {
    host.querySelector<HTMLElement>('.tr.group label.hit')!.click();
    await settle();
    expect(count('scripts.setGroupEnabled')).toBe(1);
    expect(count('scripts.setEnabled')).toBe(0);
  });
});

describe('global card: admin status and the global hotkey', () => {
  const admin = () => host.querySelector<HTMLElement>('[data-testid=admin-status]')!;
  const hint = () => host.querySelector<HTMLElement>('[data-testid=admin-hint]')!;

  it('shows "not admin" with a visible UIPI hint when the process is not elevated', () => {
    expect(store.boot!.elevated).toBe(false);
    expect(admin().dataset.elevated).toBe('false');
    expect(admin().querySelector('.admin-state > span:not(.off)')!.textContent).toBe('Not admin');
    expect(admin().getAttribute('aria-label')).toBe('supcua is not running as administrator');
    expect([...admin().querySelectorAll('.admin-state > span')].filter((n) => n.getAttribute('aria-hidden') !== 'true').map((n) => n.textContent)).toEqual(['Not admin']);
    expect(hint().textContent).toContain('admin');
    expect(hint().textContent).toContain('UIPI');
  });

  it('shows "Admin" when the host reports elevation', async () => {
    store.boot = { ...store.boot!, elevated: true };
    await settle();
    expect(admin().dataset.elevated).toBe('true');
    expect(admin().querySelector('.admin-state > span:not(.off)')!.textContent).toBe('Admin');
    expect(hint().textContent).not.toContain('UIPI');
    expect(admin().querySelector('[data-icon=shield-check]')).not.toBeNull();
  });

  it('shows the global hotkey as keycaps next to the switch and follows Settings changes', async () => {
    const gk = () => host.querySelector<HTMLElement>('[data-testid=global-hotkey]')!;
    expect(gk().textContent).toContain('Global toggle');
    expect(gk().querySelector('[data-keycaps]')!.getAttribute('data-keycaps')).toBe('rctrl');
    expect(await store.updateSettings({ global_hotkey: 'Ctrl + Alt + F8' })).toEqual({ ok: true });
    await settle();
    expect(gk().querySelector('[data-keycaps]')!.getAttribute('data-keycaps')).toBe('ctrl + alt + f8');
    expect(gk().querySelectorAll('kbd.keycap')).toHaveLength(3);
  });

  it('script hotkeys render as display-only keycaps, not buttons', () => {
    const cell = host.querySelector('.tr.row kbd.keycap');
    expect(cell).not.toBeNull();
    expect(cell!.closest('button')).toBeNull();
  });
});
