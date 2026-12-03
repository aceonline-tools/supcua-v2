<script lang="ts">
  import Icon from './Icon.svelte';
  import Keycaps from './Keycaps.svelte';
  import { t } from '../i18n';
  import type { Strokes } from '../lib/keycaps';
  let { label, strokes = [], placeholder = '', capturing, invalid = false, testId, first = false, short = false, onstart, oncancel, onclear }: {
    label: string; strokes?: Strokes; placeholder?: string; capturing: boolean; invalid?: boolean; testId?: string; first?: boolean; short?: boolean;
    onstart: () => void; oncancel: () => void; onclear?: () => void;
  } = $props();
  const has = $derived(strokes.length > 0);
</script>

<div class="ctl hk-rec kc">
  <span class="kc-val" class:capturing class:invalid={invalid && !capturing} aria-label={label} role="status" aria-live="polite">
    {#if capturing}<span class="accent ellip"><i class="rec-dot"></i>{short ? t('editor.recordingShort') : t('editor.recordingHotkey')}</span>
    {:else}<Keycaps {strokes} placeholder={placeholder || t('common.notSet')} />{/if}
  </span>
  {#if onclear}
    <button type="button" class="kc-x x-danger" class:off={!has || capturing} disabled={!has || capturing} tabindex={has && !capturing ? 0 : -1} aria-label={t('common.clearLabel', { label })} title={t('common.clear')} onclick={onclear}><Icon name="x" size={12} /></button>
  {/if}
  <button type="button" class="hk-rec-btn" class:capturing data-testid={testId} data-first={first ? '' : undefined} aria-label={t('settings.captureLabel', { label })} aria-pressed={capturing}
    onclick={() => (capturing ? oncancel() : onstart())} onblur={() => capturing && oncancel()}>
    <Icon name="keyboard" size={14} />{t('common.capture')}
  </button>
</div>
