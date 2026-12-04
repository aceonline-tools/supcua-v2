import { describe, expect, it, vi } from 'vitest';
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
    expect(document.body.querySelector(':scope > .kc-pop [data-keycaps]')!.getAttribute('data-keycaps')).toBe('ctrl + alt + shift + pagedown');
  });
});

describe('HotkeyCell show all', () => {
  it('shows a focusable show-all control only when the hotkey is cut by its column', async () => {
    document.body.replaceChildren();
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
    expect(document.body.querySelector(':scope > .kc-pop [data-keycaps]')!.getAttribute('data-keycaps')).toBe('ctrl + alt + f6 → ctrl + alt + f7');
  });
});

describe('ShowAll popover dismissal', () => {
  const popup = () => document.body.querySelector(':scope > .kc-pop');
  const make = async () => {
    const { default: ShowAll } = await import('./ShowAll.svelte');
    const host = document.createElement('div'); document.body.append(host);
    mount(ShowAll, { target: host, props: { strokes: [['ctrl', 'alt', 'f6']], cls: 'hk-more' } });
    flushSync();
    const btn = host.querySelector<HTMLButtonElement>('button')!;
    btn.focus(); btn.click(); flushSync();
    return btn;
  };
  it('Escape closes it, returns focus to the chevron and is not seen by the editor', async () => {
    document.body.replaceChildren();
    const btn = await make();
    expect(popup()).not.toBeNull();
    let seen = false;
    const spy = () => { seen = true; };
    window.addEventListener('keydown', spy);
    document.body.focus();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); flushSync();
    window.removeEventListener('keydown', spy);
    expect(popup()).toBeNull();
    expect(document.activeElement).toBe(btn);
    expect(btn.getAttribute('aria-expanded')).toBe('false');
    expect(seen).toBe(false);
  });
  it('an outside press closes it; a press inside it does not', async () => {
    document.body.replaceChildren();
    await make();
    popup()!.dispatchEvent(new Event('pointerdown', { bubbles: true })); flushSync();
    expect(popup()).not.toBeNull();
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true })); flushSync();
    expect(popup()).toBeNull();
  });
  it('is positioned inside the viewport, flipping above when there is no room below', async () => {
    document.body.replaceChildren();
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 600 });
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 400 });
    const rect = (r: Partial<DOMRect>) => ({ ...{ left: 0, right: 0, top: 0, bottom: 0, width: 0, height: 0, x: 0, y: 0, toJSON() {} }, ...r });
    const g = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) { return this.tagName === 'BUTTON' ? (rect({ left: 560, right: 576, top: 380, bottom: 398 }) as DOMRect) : (rect({}) as DOMRect); });
    const w = vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(180);
    const hh = vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(30);
    await make(); await new Promise((r) => setTimeout(r, 0)); flushSync();
    const el = popup() as HTMLElement;
    expect(parseFloat(el.style.top)).toBeLessThan(380);
    expect(parseFloat(el.style.top) + 30).toBeLessThanOrEqual(380);
    expect(parseFloat(el.style.left) + 180).toBeLessThanOrEqual(600 - 8 + 0.01);
    g.mockRestore(); w.mockRestore(); hh.mockRestore();
  });
  it('links the chevron to the popup by id and closes on a scroll or on focus moving elsewhere', async () => {
    document.body.replaceChildren();
    const btn = await make();
    const id = btn.getAttribute('aria-controls');
    expect(id).toBeTruthy();
    expect(popup()!.id).toBe(id);
    document.body.dispatchEvent(new Event('scroll')); flushSync();
    expect(popup()).toBeNull();
    expect(btn.getAttribute('aria-controls')).toBeNull();
    btn.click(); flushSync();
    expect(popup()).not.toBeNull();
    const other = document.createElement('button'); document.body.append(other);
    other.dispatchEvent(new FocusEvent('focusin', { bubbles: true })); flushSync();
    expect(popup()).toBeNull();
  });
});
