import type { Action, Hotkey, HotkeyMode, RunMode } from '../api/types';
import { t, type MsgId } from '../i18n';
import { DEFAULT_DELAY_MS } from './keySequence';
import { parseMod } from './chord';

export const runModeLabel = (m: RunMode): string => (m === 'infinite' ? t('main.runInfinite') : t('main.runOnce'));
export const hotkeyModeLabel = (m: HotkeyMode): string => (m === 'separate' ? t('main.hotkeySeparate') : t('main.hotkeyToggle'));

export function formatHotkey(h: Hotkey | null | undefined): string {
  if (!h) return t('common.none');
  return [...h.modifiers, h.key].filter(Boolean).join(' + ').toLowerCase();
}

/** The one all-modifier text the pre-chord parser accepted: generic modifiers then a sided one ("ctrl + lshift"). */
const legacyModifierKeyShape = (parts: string[]) => /^[lr](ctrl|alt|shift|win)$/i.test(parts[parts.length - 1]) && parts.slice(0, -1).every((p) => /^(ctrl|alt|shift|win)$/i.test(p));

export function parseHotkey(text: string): Hotkey | null {
  const parts = text.split(' + ').map((p) => p.trim()).filter(Boolean);
  if (parts.length === 0 || text === '(none)' || text === t('common.none')) return null;
  if (parts.length > 1 && parts.every((p) => parseMod(p)) && !legacyModifierKeyShape(parts)) return { modifiers: parts.map((p) => p.toLowerCase()), key: '' };
  const key = parts[parts.length - 1].toLowerCase().replace(/^arrow(up|down|left|right)$/, '$1');
  return { modifiers: parts.slice(0, -1).map((m) => m.toLowerCase()), key };
}

/** The delay between keys a multi-key press really uses: its own value, else the action-level default (never the remembered editor default). */
export const keyDelayText = (a: Action): string => t('editor.keyDelayApart', { ms: a.key_delay_ms ?? DEFAULT_DELAY_MS });

// Presentation only: the bridge's English diagnostics and wire types remain unchanged.
export function describeEditorAction(a: Action, scriptName?: (id: string | undefined) => string): string {
  switch (a.type) {
    case 'run_script': return t('editor.actionRunScript', { name: scriptName?.(a.script_id) ?? '' });
    case 'mouse_left_click': return t('editor.actionMouseLeftClick');
    case 'mouse_right_click': return t('editor.actionMouseRightClick');
    case 'mouse_left_double': return t('editor.actionMouseLeftDouble');
    case 'mouse_right_double': return t('editor.actionMouseRightDouble');
    case 'mouse_left_down': return t('editor.actionMouseLeftDown');
    case 'mouse_left_up': return t('editor.actionMouseLeftUp');
    case 'mouse_right_down': return t('editor.actionMouseRightDown');
    case 'mouse_right_up': return t('editor.actionMouseRightUp');
    case 'mouse_store_pos': return t('editor.actionMouseStorePos');
    case 'mouse_move_stored': return t('editor.actionMouseMoveStored');
    case 'lock_mouse': return t('editor.actionLockMouse');
    case 'unlock_mouse': return t('editor.actionUnlockMouse');
    case 'lock_keyboard': return t('editor.actionLockKeyboard');
    case 'unlock_keyboard': return t('editor.actionUnlockKeyboard');
    case 'loop_end': return t('editor.actionLoopEnd');
    case 'mouse_move': return a.source === 'found' ? t('editor.moveFound') : t('editor.moveXY', { x: a.x ?? 0, y: a.y ?? 0 });
    case 'key_press': {
      const keys = a.keys?.length ? a.keys : a.key ? [{ key: a.key }] : [];
      const base = t('editor.actionKeyPress', { keys: keys.map(k => [...(k.mods ?? []), k.key].join('+').toLowerCase()).join(' → ') });
      return keys.length > 1 ? `${base} · ${keyDelayText(a)}` : base;
    }
    case 'key_down': return t('editor.actionKeyDown', { key: (a.key ?? '').toLowerCase() });
    case 'key_up': return t('editor.actionKeyUp', { key: (a.key ?? '').toLowerCase() });
    case 'delay': return t('editor.actionDelay', { ms: a.ms ?? 0 });
    case 'wait_for_image': return t('editor.actionWaitImage', { ms: a.timeout_ms ?? 0 });
    case 'if_image': return t('editor.actionIfImage', { yes: a.then?.length ?? 0, no: a.else?.length ?? 0 });
    case 'loop': return (a.count ?? 0) === 0 ? t('editor.loopInfinite') : t('editor.loopTimes', { n: a.count ?? 0 });
    default: return a.type;
  }
}

const ACTION_TYPE_LABELS: Record<string, MsgId> = {
  "mouse_move": "editor.typeMouseMove",
  "mouse_left_click": "editor.typeMouseLeftClick",
  "mouse_right_click": "editor.typeMouseRightClick",
  "mouse_left_double": "editor.typeMouseLeftDouble",
  "mouse_right_double": "editor.typeMouseRightDouble",
  "mouse_left_down": "editor.typeMouseLeftDown",
  "mouse_left_up": "editor.typeMouseLeftUp",
  "mouse_right_down": "editor.typeMouseRightDown",
  "mouse_right_up": "editor.typeMouseRightUp",
  "mouse_store_pos": "editor.typeMouseStorePos",
  "mouse_move_stored": "editor.typeMouseMoveStored",
  "key_press": "editor.typeKeyPress",
  "key_down": "editor.typeKeyDown",
  "key_up": "editor.typeKeyUp",
  "delay": "editor.typeDelay",
  "loop": "editor.typeLoop",
  "loop_end": "editor.typeLoopEnd",
  "wait_for_image": "editor.typeWaitForImage",
  "if_image": "editor.typeIfImage",
  "run_script": "editor.typeRunScript",
  "lock_mouse": "editor.typeLockMouse",
  "unlock_mouse": "editor.typeUnlockMouse",
  "lock_keyboard": "editor.typeLockKeyboard",
  "unlock_keyboard": "editor.typeUnlockKeyboard"
};
export const actionTypeLabel = (type: string): string => ACTION_TYPE_LABELS[type] ? t(ACTION_TYPE_LABELS[type]) : type;
