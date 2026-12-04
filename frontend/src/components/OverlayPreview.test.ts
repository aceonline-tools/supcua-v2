import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import type { OverlayStyleDTO } from '../api/types';
import OverlayPreview from './OverlayPreview.svelte';

const style = {
  width: 220, height: 36, radius: 8, opacity: 1, background_opacity: 0.6, background: '#222222', text_color: '', idle_text: 'IDLE', run_text: 'RUN',
  run_show_name: false, run_progress: 'ring', idle_text_color: '', run_text_color: '', idle_background: '', run_background: '',
} as unknown as OverlayStyleDTO;

let host: HTMLElement;
let cmp: ReturnType<typeof mount> | undefined;
const ov = () => host.querySelector<HTMLElement>('.ov')!;
const arc = () => host.querySelector('[data-testid="preview-arc"]');
const ringFraction = () => { const [d, c] = arc()!.getAttribute('stroke-dasharray')!.split(' ').map(Number); return d / c; };
const advance = async (ms: number) => { await vi.advanceTimersByTimeAsync(ms); flushSync(); };

beforeEach(() => { vi.useFakeTimers(); host = document.createElement('div'); document.body.replaceChildren(host); });
afterEach(() => { if (cmp) unmount(cmp); cmp = undefined; vi.useRealTimers(); vi.unstubAllGlobals(); });

describe('OverlayPreview demo', () => {
  it('sweeps, holds at 100%, goes idle for a visible moment, then restarts', async () => {
    cmp = mount(OverlayPreview, { target: host, props: { style, phase: 'running', name: 'x', label: 'l', animate: true } });
    flushSync();
    const seen: number[] = [];
    let idleSeen = false; let heldAtFull = 0; let restarted = false;
    for (let t = 0; t < 6000; t += 40) {
      await advance(40);
      if (ov().dataset.state === 'idle') { idleSeen = true; expect(arc()).toBeNull(); expect(ov().dataset.text).toBe('IDLE'); }
      else {
        const f = ringFraction();
        if (idleSeen) restarted = true;
        if (!idleSeen) { seen.push(f); if (f >= 1) heldAtFull += 40; }
      }
    }
    expect(seen.some((f) => f > 0.15 && f < 0.95)).toBe(true);
    expect(heldAtFull).toBeGreaterThanOrEqual(250);
    expect(idleSeen).toBe(true);
    expect(restarted).toBe(true);
  });

  it('stays a static ring under prefers-reduced-motion', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true }));
    cmp = mount(OverlayPreview, { target: host, props: { style, phase: 'running', name: 'x', label: 'l', animate: true } });
    flushSync();
    for (let i = 0; i < 80; i++) { await advance(40); expect(ov().dataset.state).toBe('running'); expect(ringFraction()).toBeCloseTo(0.62, 2); }
  });
});
