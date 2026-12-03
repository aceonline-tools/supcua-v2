<script lang="ts">
  import ShowAll from './ShowAll.svelte';
  import Keycaps from './Keycaps.svelte';
  import type { Strokes } from '../lib/keycaps';
  let { strokes, placeholder = '' }: { strokes: Strokes; placeholder?: string } = $props();
  // A hotkey that does not fit its column is never cut silently: a visible, focusable control shows it whole.
  let box = $state<HTMLElement>();
  let cut = $state(false);
  $effect(() => {
    void strokes;
    const caps = box?.querySelector<HTMLElement>('.kcs');
    if (!box || !caps) { cut = false; return; }
    const measure = () => { cut = caps.scrollWidth > caps.clientWidth + 1; };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(measure);
    ro.observe(box);
    return () => ro.disconnect();
  });
</script>

<span class="hk-cellbox" bind:this={box}>
  <Keycaps {strokes} {placeholder} />
  {#if cut}<ShowAll cls="hk-more" {strokes} />{/if}
</span>
