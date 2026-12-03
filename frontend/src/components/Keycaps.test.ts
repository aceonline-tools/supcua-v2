import { describe, expect, it } from 'vitest';
import { flushSync, mount } from 'svelte';
import Keycaps from './Keycaps.svelte';
import { strokesOfLabel, strokesText } from '../lib/keycaps';

const render = (props: { strokes: string[][]; placeholder?: string }) => {
  const host = document.createElement('div');
  mount(Keycaps, { target: host, props });
  flushSync();
  return host;
};

describe('Keycaps', () => {
  it('draws one cap per key, joins combos and sequences, and reads as plain text to screen readers', () => {
    const h = render({ strokes: [['ctrl', 'a'], ['b']] });
    expect(h.querySelectorAll('kbd.keycap')).toHaveLength(3);
    expect(h.querySelectorAll('.kcs-plus')).toHaveLength(1);
    expect(h.querySelectorAll('.kcs-arrow')).toHaveLength(1);
    const root = h.querySelector('.kcs')!;
    expect(root.getAttribute('aria-label')).toBe('ctrl + a → b');
    expect(root.closest('button')).toBeNull();
  });

  it('empty is a muted placeholder, never a cap', () => {
    const h = render({ strokes: [], placeholder: 'not set' });
    expect(h.querySelector('kbd')).toBeNull();
    expect(h.querySelector('.kcs-empty')!.textContent).toBe('not set');
  });

  it('parses stored labels', () => {
    expect(strokesOfLabel('Ctrl + Shift + F')).toEqual([['ctrl', 'shift', 'f']]);
    expect(strokesOfLabel('(none)')).toEqual([]);
    expect(strokesText([['a'], ['b', 'c']])).toBe('a → b + c');
  });
});
