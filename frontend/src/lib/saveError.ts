import { ApiError } from '../api/client';
import type { Script } from '../api/types';
import { formatHotkey } from './format';
import { t } from '../i18n';
import { overlapOf, reasonMsg } from './chord';

const fields: Record<string, 'editor.saveToggleHotkey' | 'editor.saveStartHotkey' | 'editor.saveStopHotkey'> = { toggle_hotkey: 'editor.saveToggleHotkey', start_hotkey: 'editor.saveStartHotkey', stop_hotkey: 'editor.saveStopHotkey' };

const APP_FIELD: Record<string, 'settings.globalHotkey' | 'settings.overlayHotkey' | 'settings.captureHotkey'> = { global_hotkey: 'settings.globalHotkey', overlay_hotkey: 'settings.overlayHotkey', capture_hotkey: 'settings.captureHotkey' };

// Stable codes and fields select the message; backend English is never parsed or exposed.
export function saveErrorMessage(error: unknown, script: Script): string {
  if (!(error instanceof ApiError)) return t('editor.saveNoReply');
  const field = error.body.field ?? '';
  const label = t(fields[field] ?? 'editor.saveHotkey');
  const hotkey = field === 'toggle_hotkey' ? script.toggle_hotkey : field === 'start_hotkey' ? script.start_hotkey : field === 'stop_hotkey' ? script.stop_hotkey : null;
  switch (error.code) {
    case 'HOTKEY_INVALID': { const reason = reasonMsg(error.body.reason); if (reason) return t('editor.saveHotkeyReason', { label, reason: t(reason) }); return t('editor.saveHotkeyInvalid', { label, hotkey: formatHotkey(hotkey) }); }
    case 'BUSY': return t('editor.saveHotkeyBusy');
    case 'HOTKEY_REGISTER_FAILED': return t('editor.saveHotkeyRegisterFailed', { label, hotkey: formatHotkey(hotkey) });
    case 'HOTKEY_CONFLICT': {
      const conflict = error.body.conflicts?.[0];
      const over = conflict ? overlapOf(script, conflict) : null;
      if (conflict && over) return t('editor.saveHotkeyOverlap', { label, hotkey: formatHotkey(over.mine), other: formatHotkey(over.theirs), name: conflict.kind === 'self' ? script.name : conflict.kind === 'app' ? t(APP_FIELD[conflict.field] ?? 'editor.saveHotkey') : conflict.name ?? '' });
      if (conflict?.kind === 'self') return t('editor.saveHotkeySelf', { label, hotkey: formatHotkey(hotkey ?? conflict.hotkey) });
      if (conflict?.kind === 'app') return t('editor.saveHotkeyApp', { label, hotkey: formatHotkey(hotkey ?? conflict.hotkey), other: t(APP_FIELD[conflict.field] ?? 'editor.saveHotkey') });
      return conflict ? t('editor.saveHotkeyConflict', { label, hotkey: formatHotkey(hotkey ?? conflict.hotkey), name: conflict.name ?? '' }) : t('editor.saveHotkeyUsed', { label });
    }
    case 'NAME_EMPTY': return t('editor.saveNameEmpty');
    case 'NAME_TAKEN': return t('editor.saveNameTaken');
    case 'SCRIPT_CYCLE': return t('editor.saveScriptCycle');
    case 'SAVE_FAILED': return t('editor.saveFileFailed');
    case 'BAD_REQUEST': return t('editor.saveBadRequest');
    case 'SESSION_CLOSING': case 'EDITOR_CLOSED': case 'STALE_GEN': return t('editor.saveSessionClosed');
    case 'SHUTTING_DOWN': return t('editor.saveShuttingDown');
    default: return t('editor.saveInternal');
  }
}
