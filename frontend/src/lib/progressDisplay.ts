// Duplicate of ui/progress_display.go (same model, same constants): the ring shows an eased copy of the
// real progress, rate limited to a full ring per SWEEP_MS, and holds HOLD_MS at 100% after a completed run.
export const SWEEP_MS = 400;
export const HOLD_MS = 300;
export const MAX_FRAME_STEP_MS = 100;

export interface ProgressInput { allowed: boolean; slot: boolean; id: string; pass: number; fraction: number; ended: boolean; }

export interface ProgressDisplay {
  lastPass: number; tracking: boolean; runId: string; ignoreUpTo: number; pass: number; sawRun: boolean;
  target: number; shown: number; last: number; completed: boolean; holdUntil: number | null;
  suppressed: boolean; suppressId: string; suppressPass: number;
}

export const newProgressDisplay = (): ProgressDisplay => ({
  lastPass: 0, tracking: false, runId: '', ignoreUpTo: 0, pass: 0, sawRun: false, target: 0, shown: 0, last: 0,
  completed: false, holdUntil: null, suppressed: false, suppressId: '', suppressPass: 0,
});

function clear(d: ProgressDisplay): void {
  Object.assign(d, newProgressDisplay(), { lastPass: d.lastPass, suppressed: d.suppressed, suppressId: d.suppressId, suppressPass: d.suppressPass });
}

/** One sample at `now` (ms): returns the displayed fraction and whether the ring state is still shown. */
export function stepProgress(d: ProgressDisplay, now: number, inp: ProgressInput): { fraction: number; show: boolean } {
  const out = stepInner(d, now, inp);
  if (inp.allowed || !inp.slot) d.lastPass = Math.max(d.lastPass, inp.pass);
  return out;
}

function stepInner(d: ProgressDisplay, now: number, inp: ProgressInput): { fraction: number; show: boolean } {
  const off = { fraction: 0, show: false };
  if (!inp.allowed) {
    if (inp.slot && d.tracking && inp.id === d.runId) { d.last = now; return off; }
    clear(d); d.suppressed = false; return off;
  }
  if (!inp.slot) {
    d.suppressed = false;
    if (!d.tracking || !d.completed) { clear(d); return off; }
  }
  if (d.suppressed && inp.slot && inp.id === d.suppressId && inp.pass > d.suppressPass && !inp.ended) d.suppressed = false;
  if (inp.slot && d.suppressed && inp.id === d.suppressId) return off;
  if (inp.slot && (!d.tracking || inp.id !== d.runId)) {
    clear(d); d.suppressed = false;
    d.tracking = true; d.runId = inp.id; d.ignoreUpTo = d.lastPass; d.last = now;
  }
  if (inp.slot && inp.pass > d.ignoreUpTo) {
    if (inp.pass !== d.pass) {
      d.pass = inp.pass; d.sawRun = false; d.shown = 0; d.target = 0; d.completed = false; d.holdUntil = null; d.last = now;
    }
    d.target = Math.max(d.target, Math.min(Math.max(inp.fraction, 0), 1));
    if (!inp.ended) d.sawRun = true;
    else if (inp.fraction >= 1) { d.completed = true; d.target = 1; }
    else if (d.sawRun) {
      d.suppressed = true; d.suppressId = d.runId; d.suppressPass = d.pass;
      clear(d);
      return off;
    }
  }
  const dt = Math.min(Math.max(now - d.last, 0), MAX_FRAME_STEP_MS);
  d.last = now;
  d.shown = Math.min(d.target, d.shown + dt / SWEEP_MS);
  if (d.completed && d.shown >= 1) {
    if (d.holdUntil === null) d.holdUntil = now + HOLD_MS;
    if (now >= d.holdUntil) {
      d.suppressed = true; d.suppressId = d.runId; d.suppressPass = d.pass;
      clear(d);
      return off;
    }
  }
  return { fraction: d.shown, show: true };
}

/** Preview demo: a very fast script (real 0.1, then the whole pass completes), looping every CYCLE_MS. */
export const DEMO_CYCLE_MS = 2600;
export function demoInput(t: number): ProgressInput {
  const cycle = Math.floor(t / DEMO_CYCLE_MS);
  const at = t - cycle * DEMO_CYCLE_MS;
  const done = at >= 300;
  return { allowed: true, slot: at < 400, id: `demo-${cycle}`, pass: cycle + 1, fraction: done ? 1 : 0.1, ended: done };
}
