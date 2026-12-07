import { beforeEach, describe, expect, it } from 'vitest';
import { flushSync, mount } from 'svelte';
import { MockBackend } from '../api/mock';
import { editorStore } from '../lib/test-editor';
import type { AppStore } from '../lib/store.svelte';
import EditorScreen from './EditorScreen.svelte';
import editorCss from '../editor-a.css?inline';

let store: AppStore;
let host: HTMLElement;
const settle = async () => { for (let i = 0; i < 8; i++) await Promise.resolve(); flushSync(); };
const rule = (selector: string) => [...editorCss.matchAll(/([^{}]+)\{([^{}]*)\}/g)].filter((m) => m[1].split(',').some((s) => s.trim() === selector)).map((m) => m[2]);

beforeEach(async () => {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  store = await editorStore(new MockBackend(), 's3');
  mount(EditorScreen, { target: host, props: { store } });
  await settle();
});

describe('key sequence uses the row width', () => {
  const seq = ['space', 'a', 'd', 'f', 'g'].map((key) => ({ key, mods: [] as string[] }));
  const put = async () => { store.editor.script!.actions[3] = { type: 'key_press', keys: seq, key_delay_ms: 50 } as never; store.editor.selectAction(-1); await settle(); };

  it('display renders every keycap of a five-key sequence, uncapped', async () => {
    await put();
    const view = host.querySelectorAll('.action-row')[3].querySelector('.ea-seqv')!;
    expect(view.querySelectorAll('kbd')).toHaveLength(5);
  });

  it('edit holds the whole sequence in the input', async () => {
    await put();
    store.editor.selectAction(3); await settle();
    expect(host.querySelector<HTMLInputElement>('.action-row.selected .ea-seq')!.value).toBe('space → a → d → f → g');
  });

  it('the sequence cell is the flexible column: grows, and has no max-width at any container size', () => {
    const rules = rule('.ea-seqw');
    expect(rules.some((r) => /flex:1 1/.test(r))).toBe(true);
    for (const r of rules) expect(r).not.toMatch(/max-width/);
    expect(editorCss).not.toMatch(/\.ea-seq[^{}]*\{[^}]*max-width/);
    expect(rule('.ea-seqw .input').join(';')).toMatch(/padding-right:18px/);
  });

  it('the recording status is a dot inside the always-reserved padding of the sequence, never in flow; the toolbar rule is the base one', async () => {
    expect(rule('.ea-seqw .ea-recstat').join(';')).toMatch(/position:absolute/);
    expect(rule('.ea-recstat.off')).toEqual(['visibility:hidden']);
    expect(rule('.ea-recstat').join(';')).not.toMatch(/position|display:none/);
    await put();
    const w = host.querySelectorAll('.action-row')[3].querySelector('.ea-seqw')!;
    expect(w.querySelector('.ea-recstat .sr-only')!.textContent).toMatch(/^Recording/);
    expect(w.querySelector('.ea-recstat')!.classList.contains('off')).toBe(true);
  });
});
