<script lang="ts">
  import { onDestroy } from 'svelte';
  import Icon from './Icon.svelte';
  import Keycaps from './Keycaps.svelte';
  import { strokesOfLabel } from '../lib/keycaps';
  import { HotkeyRecorder } from '../lib/hotkeyRecorder.svelte';
  import { t } from '../i18n';
  import type { Client } from '../api/client';
  import type { SettingsHotkeyField } from '../api/types';
  import type { SettingResult } from '../lib/store.svelte';
  let { label, value, field, api, save }: {
    label: string; value: string; field: SettingsHotkeyField; api: Client;
    save: (display: string) => Promise<SettingResult>;
  } = $props();
  const rec = new HotkeyRecorder(() => api, () => field, (d) => save(d));
  onDestroy(() => rec.dispose());
</script>

<div class="field-wrap">
  <div class="ctl hk-rec">
    <span class="hk-rec-value kc-badge" class:capturing={rec.recording} class:invalid={!!rec.error} aria-label={label}
      role={rec.error ? 'alert' : 'status'} aria-live="polite" title={rec.error && !rec.recording ? t(rec.error.full) : undefined}>
      {#if rec.recording}<span class="accent">{t('settings.hotkeyRecording')}</span>
      {:else if rec.error}<span class="err hk-rec-err">{t(rec.error.short)}</span>
      {:else}<Keycaps fit strokes={strokesOfLabel(value, t('common.none'))} placeholder={t('common.notSet')} />{/if}
    </span>
    <button type="button" class="hk-rec-btn" data-testid={`capture-${field}`} aria-label={t('settings.captureLabel', { label })} aria-pressed={rec.recording}
      onclick={() => (rec.recording ? rec.cancel() : rec.start())} onblur={() => rec.recording && rec.cancel()}>
      <Icon name="keyboard" size={14} />{t('common.capture')}
    </button>
  </div>
</div>
