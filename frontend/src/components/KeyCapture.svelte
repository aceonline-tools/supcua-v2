<script lang="ts">
  import Icon from './Icon.svelte';
  import Keycaps from './Keycaps.svelte';
  import { t } from '../i18n';
  import { strokesText, type Strokes } from '../lib/keycaps';
  let { label, strokes = [], placeholder = '', capturing, invalid = false, testId, first = false, short = false, onstart, oncancel, onclear }: {
    label: string; strokes?: Strokes; placeholder?: string; capturing: boolean; invalid?: boolean; testId?: string; first?: boolean; short?: boolean;
    onstart: () => void; oncancel: () => void; onclear?: () => void;
  } = $props();
  const has = $derived(strokes.length > 0);
  // Hotkeys are short and are never truncated; only the cramped Start/Stop pair may cut a worst-case combo, and then a visible control shows it whole.
  let valEl = $state<HTMLElement>();
  let cut = $state(false);
  let open = $state(false);
  $effect(() => {
    void strokes;
    const caps = valEl?.querySelector<HTMLElement>('.kcs');
    if (!valEl || !caps) { cut = false; return; }
    const measure = () => { cut = caps.scrollWidth > caps.clientWidth + 1; if (!cut) open = false; };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(measure);
    ro.observe(valEl); ro.observe(caps);
    return () => ro.disconnect();
  });
</script>

<div class="ctl hk-rec kc">
  <span class="kc-val" class:capturing class:invalid={invalid && !capturing} aria-label={label} role="status" aria-live="polite" bind:this={valEl}>
    {#if capturing}<span class="accent ellip"><i class="rec-dot"></i>{short ? t('editor.recordingShort') : t('editor.recordingHotkey')}</span>
    {:else}<Keycaps fit={!short} {strokes} placeholder={placeholder || t('common.notSet')} />{/if}
    {#if cut && !capturing}<button type="button" class="kc-more" aria-expanded={open} aria-label={t('editor.showAll')} title={t('editor.showAll')} onclick={() => (open = !open)}><Icon name="chevron-down" size={12} /></button>{/if}
    {#if open && cut}<span class="kc-pop" role="dialog" aria-label={t('editor.fullText')}><Keycaps fit {strokes} /><span class="sr-only">{strokesText(strokes)}</span></span>{/if}
  </span>
  {#if onclear}
    <button type="button" class="kc-x x-danger" class:off={!has || capturing} disabled={!has || capturing} tabindex={has && !capturing ? 0 : -1} aria-label={t('common.clearLabel', { label })} title={t('common.clear')} onclick={onclear}><Icon name="x" size={12} /></button>
  {/if}
  <button type="button" class="hk-rec-btn" class:capturing data-testid={testId} data-first={first ? '' : undefined} aria-label={t('settings.captureLabel', { label })} aria-pressed={capturing}
    onclick={() => (capturing ? oncancel() : onstart())} onblur={() => capturing && oncancel()}>
    <Icon name="keyboard" size={14} />{t('common.capture')}
  </button>
</div>
