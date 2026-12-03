<script lang="ts">
  import Icon from './Icon.svelte';
  import Keycaps from './Keycaps.svelte';
  import { t } from '../i18n';
  import type { Strokes } from '../lib/keycaps';
  let { strokes, placeholder = '' }: { strokes: Strokes; placeholder?: string } = $props();
  // A hotkey that does not fit its column is never cut silently: a visible, focusable control shows it whole.
  let box = $state<HTMLElement>();
  let cut = $state(false);
  let open = $state(false);
  $effect(() => {
    void strokes;
    const caps = box?.querySelector<HTMLElement>('.kcs');
    if (!box || !caps) { cut = false; return; }
    const measure = () => { cut = caps.scrollWidth > caps.clientWidth + 1; if (!cut) open = false; };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(measure);
    ro.observe(box);
    return () => ro.disconnect();
  });
</script>

<span class="hk-cellbox" bind:this={box}>
  <Keycaps {strokes} {placeholder} />
  {#if cut}<button type="button" class="hk-more" aria-expanded={open} aria-label={t('editor.showAll')} title={t('editor.showAll')} onclick={(e) => { e.stopPropagation(); open = !open; }}><Icon name="chevron-down" size={12} /></button>{/if}
  {#if open && cut}<span class="hk-pop" role="dialog" aria-label={t('editor.fullText')}><Keycaps fit {strokes} /></span>{/if}
</span>
