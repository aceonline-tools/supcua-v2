import { ApiError } from '../api/client';
import type { Script } from '../api/types';
import { formatHotkey } from './format';

const fields: Record<string, string> = { toggle_hotkey: 'Toggle hotkey', start_hotkey: 'Start hotkey', stop_hotkey: 'Stop hotkey' };

// Stable codes and fields select the message; backend English is never parsed or exposed.
export function saveErrorMessage(error: unknown, script: Script): string {
  if (!(error instanceof ApiError)) return 'Script could not be saved: the app did not respond. Try again.';
  const field = error.body.field ?? '';
  const label = fields[field] ?? 'Hotkey';
  const hotkey = field === 'toggle_hotkey' ? script.toggle_hotkey : field === 'start_hotkey' ? script.start_hotkey : field === 'stop_hotkey' ? script.stop_hotkey : null;
  switch (error.code) {
    case 'HOTKEY_INVALID': return `${label} ${formatHotkey(hotkey)} cannot be used. Capture another key.`;
    case 'HOTKEY_CONFLICT': {
      const conflict = error.body.conflicts?.[0];
      return conflict ? `${label} ${formatHotkey(hotkey ?? conflict.hotkey)} is already used by script “${conflict.name}”. Choose another hotkey or replace it.` : `${label} is already used. Choose another hotkey.`;
    }
    case 'NAME_EMPTY': return 'Script name is required. Enter a name.';
    case 'NAME_TAKEN': return 'Script name is already used. Enter a different name.';
    case 'SAVE_FAILED': return 'Script file could not be written. Check free disk space and folder permissions, then try again.';
    case 'BAD_REQUEST': return 'Script settings contain an unsupported value. Check the hotkeys and actions, then try again.';
    case 'SESSION_CLOSING': case 'EDITOR_CLOSED': case 'STALE_GEN': return 'Script editor session has closed. Keep editing and reopen the editor to try again.';
    case 'SHUTTING_DOWN': return 'Script could not be saved while the app is closing. Keep editing and try again.';
    default: return 'Script could not be saved because the app encountered an error. Keep editing and try again.';
  }
}
