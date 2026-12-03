<script lang="ts">
  import Icon from './Icon.svelte';
  import { t } from '../i18n';
  let { label, display = '', placeholder = '', capturing, invalid = false, testId, first = false, short = false, onstart, oncancel, onclear }: {
    label: string; display?: string; placeholder?: string; capturing: boolean; invalid?: boolean; testId?: string; first?: boolean; short?: boolean;
    onstart: () => void; oncancel: () => void; onclear?: () => void;
  } = $props();
</script>

<div class="ctl hk-rec kc">
  <span class="input hk-rec-value kc-val" class:capturing class:invalid={invalid && !capturing} aria-label={label} role="status" aria-live="polite" title={capturing ? undefined : display || placeholder}>
    {#if capturing}<span class="accent ellip"><i class="rec-dot"></i>{short ? t('editor.recordingShort') : t('editor.recordingHotkey')}</span>
    {:else if display}<kbd class="ellip">{display}</kbd>
    {:else}<span class="muted ellip">{placeholder || t('common.none')}</span>{/if}
    {#if onclear && display && !capturing}<button type="button" class="kc-x" aria-label={t('common.clearLabel', { label })} title={t('common.clear')} onclick={onclear}><Icon name="x" size={12} /></button>{/if}
  </span>
  <button type="button" class="hk-rec-btn" class:capturing data-testid={testId} data-first={first ? '' : undefined} aria-label={t('settings.captureLabel', { label })} aria-pressed={capturing}
    onclick={() => (capturing ? oncancel() : onstart())} onblur={() => capturing && oncancel()}>
    <Icon name="keyboard" size={14} />{t('common.capture')}
  </button>
</div>
