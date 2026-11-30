import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { ApiError, createClient, createDefaultClient } from './api/client';
import { MockBackend, defaultSeed } from './api/mock';
import { AppStore } from './lib/store.svelte';
import { errorMessage, i18n, toErrorRef } from './i18n';
import App from './App.svelte';
import editorWindowGo from '../../bridge/editor_window.go?raw';
import editorWindowApiGo from '../../bridge/editor_window_api.go?raw';

let host: HTMLElement;
let cmp: ReturnType<typeof mount> | undefined;
const STALE = 'A newer update was found. Check again.';

async function boot(mock = new MockBackend(defaultSeed())) {
  const store = new AppStore(createClient(mock));
  const init = store.init();
  cmp = mount(App, { target: host, props: { store, copy: async () => {} } });
  await vi.advanceTimersByTimeAsync(60_000);
  await init;
  flushSync();
  return { store, mock };
}

beforeEach(() => {
  vi.useFakeTimers();
  i18n.set('en');
  host = document.createElement('div');
  document.body.replaceChildren(host);
});

afterEach(() => {
  if (cmp) unmount(cmp);
  cmp = undefined;
  i18n.set('en');
  vi.useRealTimers();
  delete (window as { chrome?: unknown }).chrome;
});

describe('retained errors re-render on a language switch without a server call', () => {
  it('error, unsaved and update.failed', async () => {
    const { store, mock } = await boot();
    store.error = toErrorRef(new ApiError({ code: 'NAME_TAKEN', message: 'server english' }));
    store.unsaved['s1'] = { code: 'SAVE_FAILED' };
    store.update = { tag: 'v9.9.9', applying: false, pct: 0, failed: { code: 'UPDATE_STALE', fallback: STALE } };
    flushSync();
    const calls = mock.calls.length;
    const banners = () => [...host.querySelectorAll('.banner')].map((b) => b.firstChild?.textContent);
    expect(banners()).toEqual(['1 change not saved to disk.', 'a script with this name already exists']);
    expect(host.querySelector('.dialog .err')?.textContent).toBe(STALE);
    expect(host.querySelector('.badge-unsaved')?.getAttribute('title')).toBe('could not write script file');

    i18n.set('vi');
    flushSync();
    expect(banners()).toEqual(['1 thay đổi chưa lưu vào đĩa.', 'Đã có kịch bản trùng tên']);
    expect(host.querySelector('.dialog .err')?.textContent).toBe('Đã có bản cập nhật mới hơn. Hãy kiểm tra lại.');
    expect(host.querySelector('.badge-unsaved')?.getAttribute('title')).toBe('Không ghi được file kịch bản');
    expect(host.querySelector('.badge-unsaved')?.textContent).toBe('chưa\u00a0lưu');
    expect(mock.calls.length).toBe(calls);

    i18n.set('en');
    flushSync();
    expect(banners()[1]).toBe('a script with this name already exists');
  });

  it('update.failed event: stale offer, other failure, and the apply catch', async () => {
    const { store, mock } = await boot();
    mock.push('update.available', { tag: 'v9.9.9' });
    mock.push('update.failed', { message: STALE });
    expect(store.update?.failed?.code).toBe('UPDATE_STALE');
    mock.push('update.failed', { message: 'update failed' });
    expect(store.update?.failed?.code).toBe('UPDATE_FAILED');
    flushSync();
    expect(host.querySelector('.dialog .err')?.textContent).toBe('update failed');
    i18n.set('vi');
    flushSync();
    expect(host.querySelector('.dialog .err')?.textContent).toBe('Cập nhật thất bại');

    const original = store.api.call;
    store.api.call = vi.fn().mockRejectedValue(new ApiError({ code: 'UPDATE_FAILED', message: 'update failed' }));
    await store.applyUpdate();
    flushSync();
    expect(store.update?.applying).toBe(false);
    expect(host.querySelector('.dialog .err')?.textContent).toBe('Cập nhật thất bại.');
    i18n.set('en');
    flushSync();
    expect(host.querySelector('.dialog .err')?.textContent).toBe('Update failed.');
    store.api.call = original;
    i18n.set('vi');

    mock.push('update.available', { tag: 'v9.9.10' });
    store.update = { ...store.update!, applying: true, failed: null };
    mock.push('update.failed', { message: STALE });
    flushSync();
    expect(host.querySelector('.dialog .err')?.textContent).toBe('Đã có bản cập nhật mới hơn. Hãy kiểm tra lại.');
  });

  it('save.failed arrives as SAVE_FAILED whatever the payload text says, and retains no English', async () => {
    const { store, mock } = await boot();
    mock.push('save.failed', { scriptId: 's1', name: 'Defense buff', message: 'some server english' });
    flushSync();
    expect(store.unsaved['s1'].code).toBe('SAVE_FAILED');
    const title = () => host.querySelector('.badge-unsaved')?.getAttribute('title');
    expect(title()).toBe('could not write script file');
    i18n.set('vi');
    flushSync();
    expect(title()).toBe('Không ghi được file kịch bản');
  });
});

it('maps every emitted Go editor failure stage and recovery paths without rendering server text', async () => {
  const { store, mock } = await boot();
  const stages = new Map([...editorWindowGo.matchAll(/failEditor\(gen,\s*"([^"]+)",\s*"([^"]+)"/g)].map((m) => [m[1], m[2]]));
  const create = /Stage:\s*"create", Message:\s*"([^"]+)"/.exec(editorWindowGo)!;
  stages.set('create', create[1]);
  // embed originates from the native host. shutdown is deliberately suppressed before emission.
  stages.set('embed', 'the editor window could not be created');
  expect(editorWindowApiGo).toMatch(/if stage == "shutdown"[\s\S]*?return/);
  expect(stages.has('reveal')).toBe(true);
  for (const [stage, message] of stages) {
    mock.push('editor.windowFailed', { gen: 1, stage, message: 'server-only english' });
    expect(store.error?.field).toBe(`editor_${stage}`);
    i18n.set('en');
    expect(errorMessage(store.error!)).toBe(`The editor stopped: ${message}`);
    i18n.set('vi');
    flushSync();
    expect(errorMessage(store.error!)).not.toMatch(/server-only english|Lỗi nội bộ/);
    if (stage === 'reveal') expect(errorMessage(store.error!)).toBe('Trình soạn thảo đã dừng: không hiện được cửa sổ soạn thảo');
  }
  mock.push('editor.windowFailed', { gen: 1, stage: 'future', message: 'server-only english' });
  expect(errorMessage(store.error!)).toBe('Trình soạn thảo đã dừng');
  i18n.set('en');
  expect(errorMessage(store.error!)).toBe('The editor stopped');
  mock.push('editor.windowFailed', { gen: 1, stage: 'renderer', message: 'server-only english', recoveredPath: 'C:\\draft.json' });
  expect(errorMessage(store.error!)).toContain('C:\\draft.json');
});

it('renders a thrown TypeError as Something went wrong in both languages', async () => {
  const { store } = await boot();
  store.api.call = vi.fn().mockRejectedValue(new TypeError('private diagnostic'));
  await store.setGlobalActive(false);
  flushSync();
  expect(host.querySelector('.banner')?.textContent).toContain('Something went wrong');
  i18n.set('vi');
  flushSync();
  expect(host.querySelector('.banner')?.textContent).toContain('Đã xảy ra lỗi');
  expect(host.textContent).not.toContain('private diagnostic');
});

it('ignores an older settings response arriving after the latest response', async () => {
  const { store } = await boot();
  const original = { ...store.settings };
  let older!: (v: unknown) => void;
  let latest!: (v: unknown) => void;
  store.api.call = vi.fn()
    .mockImplementationOnce(() => new Promise((r) => { older = r; }))
    .mockImplementationOnce(() => new Promise((r) => { latest = r; }));
  const a = store.loadSettings();
  const b = store.loadSettings();
  latest({ ...original, language: 'vi' });
  await b;
  expect(i18n.lang).toBe('vi');
  older({ ...original, language: 'en' });
  await a;
  flushSync();
  expect(i18n.lang).toBe('vi');
  expect(store.settings?.language).toBe('vi');
  expect(host.querySelector('h1')?.textContent).toBe('Kịch bản');
});

it.each(['before', 'after'])('keeps an older successful settings response when a newer request fails %s it applies', async (when) => {
  const { store } = await boot();
  const original = { ...store.settings };
  let older!: (v: unknown) => void;
  let rejectNewer!: (e: Error) => void;
  store.api.call = vi.fn()
    .mockImplementationOnce(() => new Promise((r) => { older = r; }))
    .mockImplementationOnce(() => new Promise((_, reject) => { rejectNewer = reject; }));
  const a = store.loadSettings();
  const b = store.loadSettings().catch((e) => e);
  if (when === 'before') {
    rejectNewer(new TypeError('newer request failed'));
    expect(await b).toBeInstanceOf(TypeError);
  }
  older({ ...original, language: 'vi' });
  await a;
  expect(store.settings?.language).toBe('vi');
  expect(i18n.lang).toBe('vi');
  if (when === 'after') {
    rejectNewer(new TypeError('newer request failed'));
    expect(await b).toBeInstanceOf(TypeError);
  }
  flushSync();
  expect(i18n.lang).toBe('vi');
  expect(host.querySelector('h1')?.textContent).toBe('Kịch bản');
});

describe('client error codes', () => {
  it('client_timeout and client_disconnected are their own codes and translate', async () => {
    (window as { chrome?: unknown }).chrome = { webview: { postMessage: () => {} } };
    const timed = createDefaultClient().call('state.get').catch((e) => e);
    await vi.advanceTimersByTimeAsync(30_000);
    const t = await timed;
    expect(t).toBeInstanceOf(ApiError);
    expect(t.code).toBe('CLIENT_TIMEOUT');
    expect(errorMessage(toErrorRef(t))).toBe('Request timed out');
    i18n.set('vi');
    expect(errorMessage(toErrorRef(t))).toBe('Yêu cầu quá thời gian chờ');

    i18n.set('en');
    delete (window as { chrome?: unknown }).chrome;
    const gone = createDefaultClient().call('state.get').catch((e) => e);
    await vi.advanceTimersByTimeAsync(5_000);
    const d = await gone;
    expect(d.code).toBe('CLIENT_DISCONNECTED');
    expect(errorMessage(toErrorRef(d))).toBe('Disconnected from the application. Restart it and try again.');
    i18n.set('vi');
    expect(errorMessage(toErrorRef(d))).toBe('Mất kết nối với ứng dụng. Hãy mở lại ứng dụng rồi thử lại.');
  });
});

describe('the saved language applies at app start', () => {
  it('adopts vi from settings.get on init without opening Settings, and follows settings.changed', async () => {
    const mock = new MockBackend(defaultSeed());
    await createClient(mock).call('settings.update', { patch: { language: 'vi' } });
    const { store } = await boot(mock);
    expect(store.route.name).toBe('scripts');
    expect(i18n.lang).toBe('vi');
    expect(document.documentElement.lang).toBe('vi');
    expect(host.querySelector('h1')?.textContent).toBe('Kịch bản');
    expect(host.textContent).toContain('Thư viện kịch bản');

    await store.api.call('settings.update', { patch: { language: 'en' } });
    mock.push('settings.changed', { fields: ['language'], language: 'en' });
    expect(i18n.lang).toBe('en'); // event applies before settings.get resolves
    await vi.advanceTimersByTimeAsync(10);
    flushSync();
    expect(i18n.lang).toBe('en');
    expect(host.querySelector('h1')?.textContent).toBe('Scripts');
  });
});
