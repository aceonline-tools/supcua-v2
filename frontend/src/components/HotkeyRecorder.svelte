<script lang="ts">
  import { onDestroy } from 'svelte';
  import Icon from './Icon.svelte';
  import Keycaps from './Keycaps.svelte';
  import { strokesOfLabel } from '../lib/keycaps';
  import { HotkeyRecorder } from '../lib/hotkeyRecorder.svelte';
  import { t, type MsgId } from '../i18n';
  import { FIELD_LABEL } from '../lib/editor.svelte';
  import type { Client } from '../api/client';
  import type { SettingsHotkeyField } from '../api/types';
  import type { SettingResult } from '../lib/store.svelte';
  let { label, desc, value, field, api, save }: {
    label: string; desc?: string; value: string; field: SettingsHotkeyField; api: Client;
    save: (display: string) => Promise<SettingResult>;
  } = $props();
  const rec = new HotkeyRecorder(() => api, () => field, (d) => save(d));
  const msg = (id: MsgId) => (t as (id: MsgId, p?: Record<string, string | number>) => string)(id, rec.error?.params && { ...rec.error.params, ...(rec.error.params.field ? { field: t((FIELD_LABEL as Record<string, MsgId>)[rec.error.params.field] ?? 'editor.saveHotkey') } : {}) });
  onDestroy(() => rec.dispose());
</script>

<div class="setting-row">
  <div class="hk-rec-text">
    <strong>{label}</strong>
    {#if desc}<p>{desc}</p>{/if}
    {#if rec.advisory}
      <p class="hk-advisory" role="note" data-testid={`advisory-${field}`}><Icon name="shield-alert" size={12} /><span>{t('hotkey.typingAdvisory', rec.advisory)}</span></p>
    {:else if !rec.error && !rec.recording && !value}
      <p class="hk-hint" data-testid={`hint-${field}`}>{t('settings.hotkeyHint')}</p>
    {/if}
  </div>
  <div class="ctl hk-rec hk-set">
    <span class="hk-rec-value kc-badge" class:capturing={rec.recording} class:invalid={!!rec.error} aria-label={label}
      role={rec.error ? 'alert' : 'status'} aria-live="polite" title={rec.error && !rec.recording ? msg(rec.error.full) : undefined}>
      {#if rec.recording}<span class="accent">{t('settings.hotkeyRecordingCombo')}</span>
      {:else if rec.error}<span class="err hk-rec-err">{msg(rec.error.short)}</span>
      {:else}<Keycaps fit strokes={strokesOfLabel(value, t('common.none'))} placeholder={t('common.notSet')} />{/if}
    </span>
    <button type="button" class="hk-rec-btn" data-testid={`capture-${field}`} aria-label={t('settings.captureLabel', { label })} aria-pressed={rec.recording}
      onclick={() => (rec.recording ? rec.cancel() : rec.start())} onblur={() => rec.recording && rec.cancel()}>
      <Icon name="keyboard" size={14} />{t('common.capture')}
    </button>
  </div>
</div>
