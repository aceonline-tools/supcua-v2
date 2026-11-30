import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { createClient } from '../api/client';
import { MockBackend, defaultSeed } from '../api/mock';
import { AppStore } from '../lib/store.svelte';
import { i18n } from '../i18n';
import Settings from './Settings.svelte';

let component: ReturnType<typeof mount>;
let store: AppStore;
let mock: MockBackend;
let host: HTMLDivElement;
beforeEach(async () => {
  vi.useFakeTimers(); i18n.set('en');
  mock = new MockBackend(defaultSeed()); store = new AppStore(createClient(mock));
  const initialized = store.init(); await vi.advanceTimersByTimeAsync(60_000); await initialized;
  host = document.createElement('div'); document.body.replaceChildren(host);
  component = mount(Settings, { target: host, props: { store } }); flushSync();
});
afterEach(() => { unmount(component); store.dispose(); i18n.set('en'); vi.useRealTimers(); });

it('switches every Settings section and retains controls without a server call', () => {
  const select = host.querySelector('select');
  const calls = mock.calls.length;
  i18n.set('vi'); flushSync();
  expect(host.querySelector('h1')?.textContent).toBe('Cài đặt');
  expect([...host.querySelectorAll('h2')].map(e => e.textContent)).toEqual(['Giao diện', 'Focus game', 'Overlay', 'Cấu hình', 'Giấy phép']);
  expect(host.querySelector('select')).toBe(select);
  expect(host.querySelector('[data-testid=check-updates]')?.getAttribute('aria-label')).toBe('Kiểm tra cập nhật');
  expect(host.querySelector('[data-testid=capture-global_hotkey]')?.getAttribute('aria-label')).toBe('Gán phím cho Hotkey chung');
  expect(mock.calls.length).toBe(calls);
});

it.each([
  [{ phase: 'checking' }, 'Checking…', 'Đang kiểm tra…'],
  [{ phase: 'up_to_date', current: 'v1.9.0' }, 'Up to date (v1.9.0)', 'Đã là bản mới nhất (v1.9.0)'],
  [{ phase: 'available', tag: '1.9.1' }, 'Update available v1.9.1', 'Có bản mới v1.9.1'],
  [{ phase: 'applying', tag: '1.9.1', pct: 42 }, 'Installing v1.9.1… 42%', 'Đang cài v1.9.1… 42%'],
  [{ phase: 'error', kind: 'offline' }, "Can't reach GitHub", 'Không kết nối được GitHub'],
  [{ phase: 'error', kind: 'rate_limited' }, 'GitHub rate limit reached', 'Đã hết lượt gọi GitHub'],
  [{ phase: 'error', kind: 'other' }, 'Update check failed', 'Kiểm tra cập nhật thất bại'],
  [{ phase: 'error', kind: 'stale' }, 'A newer update was found. Check again.', 'Đã có bản cập nhật mới hơn. Hãy kiểm tra lại.'],
] as const)('re-renders retained update state %j', (state, en, translated) => {
  store.updateCheck = { ...state }; flushSync();
  expect(host.querySelector('.upd-status')?.textContent).toBe(en);
  const calls = mock.calls.length; i18n.set('vi'); flushSync();
  expect(host.querySelector('.upd-status')?.textContent).toBe(translated);
  expect(mock.calls.length).toBe(calls);
});

it.each([
  ['empty', { rows: [], truncated: false }, 'No windows found.', 'Không tìm thấy cửa sổ nào.'],
  ['incomplete', { rows: [], truncated: true }, 'List incomplete. Refresh or type a name.', 'Danh sách thiếu. Tải lại hoặc nhập tên.'],
  ['partial', { rows: [{ exe: 'game.exe', title: 'Game' }], truncated: true }, 'List is partial. Refresh or type a name.', 'Danh sách chưa đầy đủ. Tải lại hoặc nhập tên.'],
  ['error', null, "Couldn't read the process list. You can still type a name.", 'Không đọc được tiến trình. Bạn vẫn có thể nhập tên.'],
] as const)('translates retained picker %s without refetching', async (_name, response, en, translated) => {
  const original = mock.call.bind(mock);
  const spy = vi.spyOn(mock, 'call').mockImplementation(async (method, params) => {
    if (method === 'processes.list') { if (!response) throw new Error('fixture'); return response; }
    return original(method, params);
  });
  (host.querySelector('[data-testid=pick-process]') as HTMLButtonElement).click();
  await vi.advanceTimersByTimeAsync(0); flushSync();
  expect(host.querySelector('.picker-msg')?.textContent).toBe(en);
  const filter = host.querySelector('[data-testid=filter-processes]');
  const calls = spy.mock.calls.length;
  i18n.set('vi'); flushSync();
  expect(host.querySelector('.picker-msg')?.textContent).toBe(translated);
  expect(host.querySelector('[data-testid=filter-processes]')).toBe(filter);
  expect(filter?.getAttribute('placeholder')).toBe('Lọc theo tên hoặc tiêu đề');
  expect(spy.mock.calls.length).toBe(calls);
});
