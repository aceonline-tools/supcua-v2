import { beforeEach, describe, expect, it } from 'vitest';
import initSrc from '../public/lang-init.js?raw';
import { catalog } from './i18n/catalog';

const html = '<div id="boot"><p id="boot-st">Starting…</p><button id="boot-go" hidden>Continue</button></div>';
const run = (lang?: string, boot?: Record<string, string>) => {
  document.body.innerHTML = html;
  document.documentElement.lang = 'en';
  const w = window as unknown as { __lang?: string; __i18nBoot?: Record<string, string> };
  w.__lang = lang;
  w.__i18nBoot = boot;
  new Function(initSrc)();
};
const text = (id: string) => document.getElementById(id)!.textContent;

describe('public/lang-init.js (first paint, before the bundle)', () => {
  beforeEach(() => run());

  it('keeps the English static text when the host injected nothing or en', () => {
    run();
    expect([text('boot-st'), text('boot-go'), document.documentElement.lang]).toEqual(['Starting…', 'Continue', 'en']);
    run('en');
    expect(text('boot-st')).toBe('Starting…');
  });

  it('swaps in Vietnamese for window.__lang=vi and matches the catalogue', () => {
    run('vi');
    expect(document.documentElement.lang).toBe('vi');
    expect(text('boot-st')).toBe(catalog['loader.starting'].vi);
    expect(text('boot-go')).toBe(catalog['loader.continue'].vi);
  });

  it('prefers the host-provided __i18nBoot entries', () => {
    run('vi-VN', { 'loader.starting': 'Đang mở…' });
    expect(text('boot-st')).toBe('Đang mở…');
    expect(text('boot-go')).toBe('Tiếp tục');
  });

  it('is a no-op for an unknown language', () => {
    run('fr');
    expect(text('boot-st')).toBe('Starting…');
  });
});
