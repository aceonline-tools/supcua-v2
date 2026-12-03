<script lang="ts">
  import { strokesText, type Strokes } from '../lib/keycaps';
  let { strokes, placeholder = '' }: { strokes: Strokes; placeholder?: string } = $props();
  const text = $derived(strokesText(strokes));
</script>

{#if strokes.length}
  <span class="kcs" role="img" aria-label={text} data-keycaps={text}>{#each strokes as stroke, i}{#if i}<span class="kcs-arrow"></span>{/if}{#each stroke as k, j}{#if j}<span class="kcs-plus"></span>{/if}<kbd class="keycap">{k}</kbd>{/each}{/each}</span>
{:else}
  <span class="kcs kcs-empty muted">{placeholder}</span>
{/if}
