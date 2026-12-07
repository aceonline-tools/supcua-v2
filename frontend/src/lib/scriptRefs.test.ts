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
});
