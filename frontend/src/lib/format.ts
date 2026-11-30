import type { Hotkey, HotkeyMode, RunMode } from '../api/types';
import { t } from '../i18n';

export const runModeLabel = (m: RunMode): string => (m === 'infinite' ? t('main.runInfinite') : t('main.runOnce'));
export const hotkeyModeLabel = (m: HotkeyMode): string => (m === 'separate' ? t('main.hotkeySeparate') : t('main.hotkeyToggle'));

// Parity with ui/hotkey_input.go FormatHotkey.
export function formatHotkey(h: Hotkey | null | undefined): string {
  if (!h) return '(none)';
  const mods = h.modifiers.map((m) => m.charAt(0).toUpperCase() + m.slice(1));
  return [...mods, h.key.toUpperCase()].join(' + ');
}

export function parseHotkey(text: string): Hotkey | null {
  const parts = text.split(' + ').map((p) => p.trim()).filter(Boolean);
  if (parts.length === 0 || text === '(none)') return null;
  const key = parts[parts.length - 1].toLowerCase().replace(/^arrow(up|down|left|right)$/, '$1');
  return { modifiers: parts.slice(0, -1).map((m) => m.toLowerCase()), key };
}
