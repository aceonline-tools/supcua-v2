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
    expect(strokesOfLabel('F6 → ctrl + F7')).toEqual([['f6'], ['ctrl', 'f7']]);
  });
});

describe('KeyCapture show all', () => {
  it('a cut combo gets a keyboard-reachable show-all control with the full text; an uncut one does not', async () => {
    const { default: KeyCapture } = await import('./KeyCapture.svelte');
    const mk = (cut: boolean) => {
      const orig = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'scrollWidth');
      Object.defineProperty(HTMLElement.prototype, 'scrollWidth', { configurable: true, get() { return this.classList.contains('kcs') && cut ? 300 : 0; } });
      const host = document.createElement('div'); document.body.append(host);
      mount(KeyCapture, { target: host, props: { label: 'Start hotkey', short: true, capturing: false, strokes: [['ctrl', 'alt', 'shift', 'pagedown']], onstart() {}, oncancel() {} } });
      flushSync();
      if (orig) Object.defineProperty(HTMLElement.prototype, 'scrollWidth', orig);
      return host;
    };
    expect(mk(false).querySelector('.kc-more')).toBeNull();
    const h = mk(true);
    const more = h.querySelector<HTMLButtonElement>('.kc-more')!;
    expect(more.getAttribute('aria-label')).toBe('Show all');
    more.click(); flushSync();
    expect(h.querySelector('.kc-pop [data-keycaps]')!.getAttribute('data-keycaps')).toBe('ctrl + alt + shift + pagedown');
  });
});

describe('HotkeyCell show all', () => {
  it('shows a focusable show-all control only when the hotkey is cut by its column', async () => {
    const { default: HotkeyCell } = await import('./HotkeyCell.svelte');
    const mk = (cut: boolean) => {
      const orig = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'scrollWidth');
      Object.defineProperty(HTMLElement.prototype, 'scrollWidth', { configurable: true, get() { return this.classList.contains('kcs') && cut ? 300 : 0; } });
      const host = document.createElement('div'); document.body.append(host);
      mount(HotkeyCell, { target: host, props: { strokes: [['ctrl', 'alt', 'f6'], ['ctrl', 'alt', 'f7']] } });
      flushSync();
      if (orig) Object.defineProperty(HTMLElement.prototype, 'scrollWidth', orig);
      return host;
    };
    expect(mk(false).querySelector('.hk-more')).toBeNull();
    const h = mk(true);
    h.querySelector<HTMLButtonElement>('.hk-more')!.click(); flushSync();
    expect(h.querySelector('.hk-pop [data-keycaps]')!.getAttribute('data-keycaps')).toBe('ctrl + alt + f6 → ctrl + alt + f7');
  });
});
