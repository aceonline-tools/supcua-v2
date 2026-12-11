import type { Client } from '../api/client';
import type { SettingsHotkeyField } from '../api/types';
import type { SettingResult } from './store.svelte';
import type { MsgId } from '../i18n';
import { isBareTypableDisplay } from './hotkeyAdvice';
import { parseHotkey } from './format';
import { layoutSwitchGesture, overlapsOnly, reasonMsg } from './chord';

// Ids, not text, so a language switch re-renders a retained error: the short text goes in the field box
// (one ellipsized line), the full sentence in its tooltip.
export type RecorderMessage = { short: MsgId; full: MsgId; params?: Record<string, string | number>; /** also shown as a full sentence under the label */ detail?: boolean };
export const MSGS: Record<'invalid' | 'register' | 'restore' | 'busy' | 'inProgress', RecorderMessage> = {
  invalid: { short: 'settings.hotkeyInvalid', full: 'settings.hotkeyInvalidFull' },
  register: { short: 'settings.hotkeyInUseOs', full: 'settings.hotkeyInUseOsFull' },
  restore: { short: 'settings.hotkeyRestoreFailed', full: 'settings.hotkeyRestoreFailedFull' },
  busy: { short: 'settings.hotkeyBusy', full: 'settings.hotkeyBusyFull' },
  inProgress: { short: 'settings.hotkeyChangeBusy', full: 'settings.hotkeyChangeBusyFull' },
};

/**
 * Records one Settings hotkey through the host (settings.capture.*). The host mutes every global
 * hotkey for the duration; this class always ends the capture before saving, so they are restored
 * on success, cancel, blur, error and teardown alike. The result is saved through the normal
 * settings path (same validation and registration); a refusal keeps the old value and sets `error`.
 */
export class HotkeyRecorder {
  recording = $state(false);
  error = $state<RecorderMessage | null>(null);
  /** Set after a bare letter/digit was saved: non-blocking, cleared on the next recording. */
  advisory = $state<{ hotkey: string; key: string } | null>(null);
  /** Set after a modifier-only chord equal to an active OS layout-switch gesture was saved: non-blocking. */
  layoutAdvisory = $state<{ gesture: string } | null>(null);
  private id: number | null = null;
  private busy = false;
  private starting = false;
  private cancelWhileStarting = false;
  private offs: (() => void)[];
  private get api(): Client { return this.getApi(); }

  constructor(
    private getApi: () => Client,
    private field: () => SettingsHotkeyField,
    private save: (display: string) => Promise<SettingResult>,
    private layout: () => readonly string[] | undefined = () => undefined,
  ) {
    this.offs = [
      getApi().on('settings.capture.hotkey', (e) => void this.onHotkey(e)),
      getApi().on('settings.capture.ended', (e) => { if (e.capture_id === this.id) this.reset(); }),
    ];
  }

  private reset() { this.id = null; this.recording = false; }

  async start(): Promise<void> {
    if (this.recording || this.busy) return;
    this.error = null;
    this.advisory = null;
    this.layoutAdvisory = null;
    this.busy = this.starting = true;
    this.cancelWhileStarting = false;
    this.recording = true;
    try {
      const { capture_id } = await this.api.call('settings.capture.start', { field: this.field() });
      if (this.cancelWhileStarting) {
        // cancelled (blur, Cancel, unmount) while the start was in flight: stop the capture that was just opened
        await this.api.call('settings.capture.stop', { capture_id }).catch(() => {});
      } else {
        this.id = capture_id;
      }
    } catch {
      this.recording = false;
      if (!this.cancelWhileStarting) this.error = MSGS.busy;
    } finally {
      this.cancelWhileStarting = false;
      this.busy = this.starting = false;
    }
  }

  /** Cancel: the value is left unchanged. Safe while the start RPC is still pending. */
  async cancel(): Promise<void> {
    if (this.starting) this.cancelWhileStarting = true;
    const id = this.id;
    this.reset();
    if (id !== null) await this.api.call('settings.capture.stop', { capture_id: id }).catch(() => {});
  }

  private async onHotkey(e: { capture_id: number; field: SettingsHotkeyField; hotkey: { modifiers: string[]; key: string } | null; display: string }) {
    if (e.capture_id !== this.id || e.field !== this.field() || this.busy) return;
    this.busy = true;
    try {
      const bareEscape = e.hotkey !== null && e.hotkey.key === 'escape' && e.hotkey.modifiers.length === 0;
      await this.cancel(); // restores the muted hotkeys before anything is rebound
      if (bareEscape || !e.display) return;
      const res = await this.save(e.display);
      if (res.ok) {
        if (isBareTypableDisplay(e.display)) this.advisory = { hotkey: e.display, key: (parseHotkey(e.display)?.key ?? e.display).toUpperCase() };
        const gesture = layoutSwitchGesture(parseHotkey(e.display), this.layout());
        if (gesture) this.layoutAdvisory = { gesture };
      } else if (res.code === 'HOTKEY_CONFLICT' && res.conflict) {
        const { name, field, hotkey, app } = res.conflict;
        const mine = parseHotkey(e.display), theirs = hotkey ? parseHotkey(hotkey) : null;
        const over = !!mine && !!theirs && overlapsOnly(mine, theirs);
        const params = { name, field, hotkey: hotkey ?? '', mine: e.display };
        this.error = app ? { short: 'settings.hotkeyAppOverlap', full: 'settings.hotkeyAppOverlapFull', params, detail: true }
          : over ? { short: 'settings.hotkeyScriptOverlap', full: 'settings.hotkeyScriptOverlapFull', params, detail: true }
          : { short: 'settings.hotkeyScriptConflict', full: 'settings.hotkeyScriptConflictFull', params };
      } else if (res.code === 'INVALID_SETTING' && reasonMsg(res.reason)) {
        const id = reasonMsg(res.reason)!;
        this.error = { short: 'settings.hotkeyNotAllowed', full: id, detail: true };
      } else {
        this.error = res.code === 'BUSY' ? MSGS.inProgress : res.code === 'HOTKEY_RESTORE_FAILED' ? MSGS.restore : res.code === 'HOTKEY_REGISTER_FAILED' ? MSGS.register : MSGS.invalid;
      }
    } finally {
      this.busy = false;
    }
  }

  dispose(): void {
    this.offs.forEach((off) => off());
    void this.cancel();
  }
}
