import type { Action } from '../api/types';

export interface ScriptRefInfo { id: string; name: string; refs?: string[] }

/** IDs of the scripts an action list runs through run_script rows, descending into loop, then and else bodies. */
export function scriptRefs(actions: Action[] | undefined): string[] {
  const out = new Set<string>();
  const walk = (list: Action[] | undefined) => {
    for (const a of list ?? []) {
      if (a.type === 'run_script' && a.script_id) out.add(a.script_id);
      walk(a.actions); walk(a.then); walk(a.else);
    }
  };
  walk(actions);
  return [...out];
}

/** True when script `from` runs script `target`, directly or through other scripts. */
export function scriptReaches(scripts: ScriptRefInfo[], from: string, target: string): boolean {
  const byId = new Map(scripts.map((s) => [s.id, s]));
  const seen = new Set<string>();
  const stack = [from];
  while (stack.length) {
    const id = stack.pop()!;
    for (const ref of byId.get(id)?.refs ?? []) {
      if (ref === target) return true;
      if (!seen.has(ref)) { seen.add(ref); stack.push(ref); }
    }
  }
  return false;
}

/** Scripts a Script row of `selfId` may run: never itself and never a script that (transitively) runs it. Sorted by name. */
export function pickableScripts(scripts: ScriptRefInfo[], selfId: string): ScriptRefInfo[] {
  return scripts
    .filter((s) => s.id !== selfId && !scriptReaches(scripts, s.id, selfId))
    .sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }));
}
