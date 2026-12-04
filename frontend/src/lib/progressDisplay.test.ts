import { describe, expect, it } from 'vitest';
import { HOLD_MS, MAX_FRAME_STEP_MS, SWEEP_MS, demoInput, newProgressDisplay, stepProgress, type ProgressInput } from './progressDisplay';

const TICK = 1000 / 12;
const inp = (pass: number, fraction: number, ended = false, over: Partial<ProgressInput> = {}): ProgressInput =>
  ({ allowed: true, slot: true, id: 's', pass, fraction, ended, ...over });

describe('progress display model (mirrors ui/progress_display_test.go)', () => {
  it('a fast jump sweeps through intermediate values, monotonic, within the sweep time', () => {
    const d = newProgressDisplay(); const fr: number[] = [];
    for (let i = 0; i < 12; i++) fr.push(stepProgress(d, i * TICK, i < 2 ? inp(1, 0.1) : inp(1, 1, true)).fraction);
    expect(fr.slice(0, 10).every((v, i, a) => i === 0 || v >= a[i - 1])).toBe(true);
    expect(fr.filter((v) => v > 0.1 + 1e-9 && v < 1 - 1e-9).length).toBeGreaterThanOrEqual(3);
    const reach = fr.findIndex((v) => v >= 1);
    expect((reach - 1) * TICK).toBeLessThanOrEqual(SWEEP_MS + TICK);
  });

  it('never shows more than the real fraction', () => {
    const d = newProgressDisplay();
    for (let i = 0; i < 30; i++) {
      const real = Math.min(i * 0.07, 0.8);
      expect(stepProgress(d, i * TICK, inp(1, real)).fraction).toBeLessThanOrEqual(real + 1e-9);
    }
  });

  it('is monotonic within a pass when the real value dips', () => {
    const d = newProgressDisplay(); let prev = 0;
    [0.2, 0.5, 0.3, 0.1, 0.6, 0.55, 0.9].forEach((f, i) => {
      const v = stepProgress(d, i * TICK, inp(1, f)).fraction;
      expect(v).toBeGreaterThanOrEqual(prev - 1e-9); prev = v;
    });
  });

  it('a new pass restarts at its own value without sweeping down', () => {
    const d = newProgressDisplay();
    for (let i = 0; i < 12; i++) stepProgress(d, i * TICK, inp(1, 0.9));
    const r = stepProgress(d, 12 * TICK, inp(2, 0.02));
    expect(r.show).toBe(true); expect(r.fraction).toBeLessThanOrEqual(0.02 + 1e-9);
  });

  it('ignores a stale previous-pass sample at run start', () => {
    const d = newProgressDisplay();
    for (let i = 0; i < 3; i++) stepProgress(d, i * TICK, inp(4, 1, true, { id: 'old' }));
    stepProgress(d, 3000, inp(4, 1, true, { slot: false }));
    for (let i = 0; i < 4; i++) expect(stepProgress(d, 4000 + i * TICK, inp(4, 1, true, { id: 'new' }))).toEqual({ fraction: 0, show: true });
    let prev = 0;
    for (let i = 4; i < 12; i++) {
      const v = stepProgress(d, 4000 + i * TICK, inp(5, 0.3, false, { id: 'new' })).fraction;
      expect(v).toBeGreaterThanOrEqual(prev - 1e-9); expect(v).toBeLessThanOrEqual(0.3 + 1e-9); prev = v;
    }
    expect(prev).toBeGreaterThan(0.29);
  });

  it('completion sweeps to 100%, holds, then idles; the hold survives the slot release', () => {
    const d = newProgressDisplay();
    stepProgress(d, 0, inp(1, 0.1)); stepProgress(d, TICK, inp(1, 0.1));
    const end = 2 * TICK; let reached = -1; let idleAt = -1;
    for (let i = 0; i < 40; i++) {
      const now = end + i * TICK;
      const r = stepProgress(d, now, inp(1, 1, true, { slot: now - end < 100 }));
      if (r.fraction >= 1 && reached < 0) reached = now;
      if (!r.show) { idleAt = now; break; }
    }
    expect(reached).toBeGreaterThan(0); expect(idleAt - reached).toBeGreaterThanOrEqual(HOLD_MS);
  });

  it('a stop goes idle at once and stays idle while the slot lingers', () => {
    const d = newProgressDisplay();
    for (let i = 0; i < 5; i++) stepProgress(d, i * TICK, inp(1, 0.4));
    for (let i = 5; i < 9; i++) expect(stepProgress(d, i * TICK, inp(1, 0.4, true))).toEqual({ fraction: 0, show: false });
    expect(stepProgress(d, 9 * TICK, inp(1, 0.4, true, { slot: false })).show).toBe(false);
    expect(stepProgress(d, 10 * TICK, inp(2, 0.05)).show).toBe(true);
  });

  it('the demo input loops with fresh passes', () => {
    expect(demoInput(0)).toMatchObject({ pass: 1, fraction: 0.1, ended: false });
    expect(demoInput(500)).toMatchObject({ pass: 1, fraction: 1, ended: true, slot: false });
    expect(demoInput(2700)).toMatchObject({ pass: 2, fraction: 0.1 });
  });
});

describe('re-enable and stalls (mirrors the Go tests)', () => {
  it('resumes the live pass when progress is re-enabled mid-run', () => {
    const d = newProgressDisplay();
    stepProgress(d, 0, inp(1, 0.3));
    expect(stepProgress(d, TICK, inp(1, 0.4, false, { allowed: false })).show).toBe(false);
    stepProgress(d, 2 * TICK, inp(1, 0.45, false, { allowed: false }));
    let prev = 0;
    for (let i = 3; i < 6; i++) {
      const r = stepProgress(d, i * TICK, inp(1, 0.5));
      expect(r.show).toBe(true); expect(r.fraction).toBeGreaterThanOrEqual(prev - 1e-9); expect(r.fraction).toBeLessThanOrEqual(0.5 + 1e-9); prev = r.fraction;
    }
    let reached = -1; let idleAt = -1;
    for (let i = 6; i < 40; i++) {
      const r = stepProgress(d, i * TICK, inp(1, 1, true));
      if (r.fraction >= 1 && reached < 0) reached = i * TICK;
      if (!r.show) { idleAt = i * TICK; break; }
    }
    expect(reached).toBeGreaterThan(0); expect(idleAt - reached).toBeGreaterThanOrEqual(HOLD_MS);
  });

  it('a stale pass is still ignored after a disabled period between runs', () => {
    const d = newProgressDisplay();
    stepProgress(d, 0, inp(4, 1, true));
    stepProgress(d, TICK, inp(4, 1, true, { allowed: false }));
    stepProgress(d, 2 * TICK, inp(4, 1, true, { allowed: false, slot: false }));
    stepProgress(d, 3 * TICK, inp(4, 1, true, { slot: false }));
    expect(stepProgress(d, 4 * TICK, inp(4, 1, true, { id: 'n' }))).toEqual({ fraction: 0, show: true });
  });

  it('a large time gap advances at most one capped step', () => {
    const d = newProgressDisplay();
    stepProgress(d, 0, inp(1, 0.1));
    const r = stepProgress(d, 5000, inp(1, 1));
    expect(r.fraction).toBeLessThanOrEqual(0.1 + MAX_FRAME_STEP_MS / SWEEP_MS + 1e-9); expect(r.fraction).toBeLessThan(1);
  });
});
