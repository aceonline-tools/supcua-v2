import type { Hotkey } from '../api/types';
import { canonMods, type KeyStroke } from './keySequence';

/** One inner array per stroke (a combo), one cap per key in it. Display only. */
export type Strokes = string[][];

const lower = (s: string) => s.toLowerCase();

export const strokesOfHotkey = (h: Hotkey | null | undefined): Strokes => (h && (h.key || h.modifiers.length) ? [[...h.modifiers, h.key].filter(Boolean).map(lower)] : []);

/** A stored label such as "ctrl + shift + f"; the "(none)" placeholder and empty text mean no key. */
export function strokesOfLabel(label: string | null | undefined, none = ''): Strokes {
  const v = (label ?? '').trim();
  if (!v || v === none || v === '(none)') return [];
  return v.split(/\s*(?:\u2192|->)\s*/).filter(Boolean).map((part) => part.split(/\s*\+\s+/).filter(Boolean).map(lower));
}

export const strokesOfSequence = (keys: readonly KeyStroke[]): Strokes => keys.map((k) => [...canonMods(k.mods), k.key].map(lower));
export const strokesOfKey = (key: string | null | undefined): Strokes => (key ? [[lower(key)]] : []);
export const strokesText = (s: Strokes): string => s.map((x) => x.join(" + ")).join(' → ');
