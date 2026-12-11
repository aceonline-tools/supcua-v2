import type { Hotkey } from '../api/types';
import { parseHotkey } from './format';

/** A bare letter or digit types text, so it also fires while the player types in game chat. Combos, F-keys and modifier taps do not. */
export function isBareTypable(h: Hotkey | null | undefined): boolean {
  return !!h && h.modifiers.length === 0 && /^[a-z0-9]$/i.test(h.key);
}

export const isBareTypableDisplay = (display: string): boolean => isBareTypable(parseHotkey(display));
