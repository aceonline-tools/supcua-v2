import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { createClient } from '../api/client';
import { MockBackend } from '../api/mock';
import { AppStore } from '../lib/store.svelte';
import OverlayStyle from './OverlayStyle.svelte';

let mock: MockBackend;
let store: AppStore;
let host: HTMLElement;
let cmp: ReturnType<typeof mount> | undefined;

const settle = async () => { for (let i = 0; i < 8; i++) { await Promise.resolve(); flushSync(); } };
const field = (label: string) => host.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`)!;
const last = () => mock.calls.filter((c) => c.method === 'overlay.setStyle').at(-1)!.params as Record<string, unknown>;
async function typeAndCommit(label: string, v: string) {
  const el = field(label);
  el.value = v;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
  el.dispatchEvent(new Event('blur'));
  await settle();
  await vi.advanceTimersByTimeAsync(130);
  await settle();
}
const preview = (s: 'idle' | 'run' | 'disabled') => host.querySelector<HTMLElement>(`[data-testid="preview-${s}"] .ov`)!;

beforeEach(async () => {
  vi.useFakeTimers();
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mock = new MockBackend();
  store = new AppStore(createClient(mock));
  await store.init();
  cmp = mount(OverlayStyle, { target: host, props: { store } });
  flushSync();
});
afterEach(() => { if (cmp) unmount(cmp); cmp = undefined; vi.useRealTimers(); });

describe('per-state overlay settings', () => {
  it('shows today\'s defaults in both previews', () => {
    expect(preview('idle').dataset).toMatchObject({ text: 'IDLE', colour: '#808080', bg: '#404040' });
    expect(preview('run').dataset).toMatchObject({ text: 'RUN: sample_script', colour: '#00FF00', bg: '#404040', progress: '' });
    expect(field('Idle – Text').value).toBe('IDLE');
    expect(field('Running – Text').value).toBe('RUN');
  });

  it('custom idle text and colours reach the backend and the preview', async () => {
    await typeAndCommit('Idle – Text', 'WAIT');
    await typeAndCommit('Idle – Text colour (hex)', '#ffcc00');
    await typeAndCommit('Idle – Background / accent colour (hex)', '#102030');
    expect(last()).toMatchObject({ idle_text: 'WAIT', idle_text_color: '#FFCC00', idle_background: '#102030' });
    expect(preview('idle').dataset).toMatchObject({ text: 'WAIT', colour: '#FFCC00', bg: '#102030' });
    expect(preview('run').dataset.bg).toBe('#404040');
  });

  it('custom running text and colours; an emptied text shows no text', async () => {
    await typeAndCommit('Running – Text', 'GO');
    await typeAndCommit('Running – Text colour (hex)', '#00FFFF');
    await typeAndCommit('Running – Background / accent colour (hex)', '#220044');
    expect(preview('run').dataset).toMatchObject({ text: 'GO: sample_script', colour: '#00FFFF', bg: '#220044' });
    await typeAndCommit('Running – Text', '');
    expect(preview('run').dataset.text).toBe('sample_script');
  });

  it('rejects an invalid colour without sending it', async () => {
    const before = mock.calls.filter((c) => c.method === 'overlay.setStyle').length;
    await typeAndCommit('Running – Text colour (hex)', 'purple');
    expect(mock.calls.filter((c) => c.method === 'overlay.setStyle').length).toBe(before);
    expect(field('Running – Text colour (hex)').getAttribute('aria-invalid')).toBe('true');
  });

  it('the script-name toggle drops and restores the name in the preview', async () => {
    const sw = host.querySelector<HTMLButtonElement>('[role="switch"][aria-labelledby="ov-show-name"]')!;
    expect(sw.getAttribute('aria-checked')).toBe('true');
    sw.click(); await settle(); await vi.advanceTimersByTimeAsync(130); await settle();
    expect(last()).toMatchObject({ run_show_name: false });
    expect(preview('run').dataset.text).toBe('RUN');
    sw.click(); await settle(); await vi.advanceTimersByTimeAsync(130); await settle();
    expect(preview('run').dataset.text).toBe('RUN: sample_script');
  });

  it('progress modes show a ring or a spinner with the percentage', async () => {
    const radio = (name: string) => Array.from(host.querySelectorAll<HTMLButtonElement>('[role="radio"]')).find((b) => b.textContent?.trim() === name)!;
    expect(host.querySelector('[data-testid="preview-run"] [data-testid="preview-indicator"]')).toBeNull();
    radio('Ring').click(); await settle(); await vi.advanceTimersByTimeAsync(130); await settle();
    expect(last()).toMatchObject({ run_progress: 'ring' });
    expect(host.querySelector('[data-testid="preview-run"] [data-testid="preview-arc"]')).not.toBeNull();
    expect(host.querySelectorAll('[data-testid="preview-run"] [data-testid="preview-indicator"] circle')).toHaveLength(2);
    expect(host.querySelector('[data-testid="preview-run"] .dot')).toBeNull();
    radio('Percent').click(); await settle(); await vi.advanceTimersByTimeAsync(130); await settle();
    expect(host.querySelector('[data-testid="preview-run"] [data-testid="preview-pct"]')?.textContent).toMatch(/^\d{1,3}%$/);
    expect(host.querySelector('[data-testid="preview-idle"] [data-testid="preview-glyph-idle"]')).not.toBeNull();
    expect(host.querySelector('[data-testid="preview-idle"] [data-testid="preview-arc"]')).toBeNull();
    expect(host.querySelector('[data-testid="preview-disabled"] [data-testid="preview-glyph-disabled"]')).not.toBeNull();
  });

  it('disabled has its own text and colours like idle and running', async () => {
    await typeAndCommit('Disabled – Text', 'OFF');
    expect(last()).toMatchObject({ disabled_text: 'OFF' });
    await typeAndCommit('Disabled – Text colour (hex)', '#cc0000');
    expect(last()).toMatchObject({ disabled_text_color: '#CC0000' });
    await typeAndCommit('Disabled – Text', '');
    expect(last()).toMatchObject({ disabled_text: '' });
    expect(preview('disabled').dataset.text).toBe('');
  });

  it('reset restores every per-state default', async () => {
    await typeAndCommit('Idle – Text', 'WAIT');
    Array.from(host.querySelectorAll('button')).find((b) => b.textContent?.includes('Reset to defaults'))!.click();
    await settle(); await vi.advanceTimersByTimeAsync(130); await settle();
    expect(preview('idle').dataset.text).toBe('IDLE');
  });

  it('preview mirrors size, radius and opacity', async () => {
    const el = preview('idle');
    expect(Number(el.style.opacity)).toBeCloseTo(200 / 255, 4);
    expect(el.style.getPropertyValue('--w')).toBe('136');
    expect(el.style.getPropertyValue('--h')).toBe('32');
  });
});
