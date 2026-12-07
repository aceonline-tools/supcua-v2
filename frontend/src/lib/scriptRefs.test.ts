import { describe, expect, it } from 'vitest';
import { pickableScripts, scriptReaches, scriptRefs } from './scriptRefs';

const S = (id: string, name: string, refs: string[] = []) => ({ id, name, refs });

describe('script references', () => {
  it('collects ids through loop, then and else bodies without duplicates', () => {
    expect(scriptRefs([
      { type: 'loop', actions: [{ type: 'run_script', script_id: 'a' }] },
      { type: 'if_image', then: [{ type: 'run_script', script_id: 'b' }], else: [{ type: 'run_script', script_id: 'a' }] },
      { type: 'run_script', script_id: '' },
    ])).toEqual(['a', 'b']);
  });

  it('reaches transitively and survives reference loops', () => {
    const all = [S('a', 'A', ['b']), S('b', 'B', ['c']), S('c', 'C', ['b'])];
    expect(scriptReaches(all, 'a', 'c')).toBe(true);
    expect(scriptReaches(all, 'c', 'a')).toBe(false);
  });

  it('never offers the edited script or a script that runs it, directly or indirectly', () => {
    const all = [S('self', 'Self'), S('direct', 'Direct', ['self']), S('indirect', 'Indirect', ['direct']), S('free', 'Free'), S('also', 'also free', ['free'])];
    expect(pickableScripts(all, 'self').map((s) => s.id)).toEqual(['also', 'free']);
  });

  it('has no depth cutoff: a script 40 levels up still reaches the edited one', () => {
    const all = Array.from({ length: 41 }, (_, i) => S(`s${i}`, `S${i}`, i ? [`s${i - 1}`] : []));
    expect(scriptReaches(all, 's40', 's0')).toBe(true);
    expect(pickableScripts(all, 's0').length).toBe(0);
  });

  it('stays fast on a DAG with heavily repeated references', () => {
    const all = Array.from({ length: 80 }, (_, i) => S(`s${i}`, `S${i}`, i < 79 ? Array(10).fill(`s${i + 1}`) : []));
    const t0 = performance.now();
    expect(scriptReaches(all, 's0', 'nope')).toBe(false);
    expect(pickableScripts(all, 's79').length).toBe(0);
    expect(performance.now() - t0).toBeLessThan(1000);
  });
});
