<script lang="ts" module>
  let counter = 0;
</script>

<script lang="ts">
  import { tick } from 'svelte';
  import Icon from './Icon.svelte';
  import Keycaps from './Keycaps.svelte';
  import { t } from '../i18n';
  import type { Strokes } from '../lib/keycaps';
  let { strokes, cls = '' }: { strokes: Strokes; cls?: string } = $props();
  const PX = String.fromCharCode(112, 120);
  const uid = `showall-${++counter}`;
  let open = $state(false);
  let btn = $state<HTMLButtonElement>();
  let pop = $state<HTMLElement>();
  let pos = $state({ left: 0, top: 0 });
  // The popup lives on <body> with fixed coordinates: no clipping ancestor (table / card / scroller) can cut it.
  const portal = (node: HTMLElement) => { document.body.appendChild(node); return { destroy: () => node.remove() }; };
  async function place() {
    await tick();
    if (!btn || !pop) return;
    const a = btn.getBoundingClientRect(), w = pop.offsetWidth, h = pop.offsetHeight, vw = innerWidth, vh = innerHeight, m = 8;
    const left = Math.max(m, Math.min(a.right - w, vw - w - m));
    let top = a.bottom + 4;
    if (top + h > vh - m) top = a.top - h - 4;
    pos = { left, top: Math.max(m, Math.min(top, vh - h - m)) };
  }
  function toggle(e: MouseEvent) { e.stopPropagation(); open = !open; }
  $effect(() => {
    if (!open) return;
    void place();
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); open = false; btn?.focus(); } };
    const press = (e: Event) => { const n = e.target as Node; if (!btn?.contains(n) && !pop?.contains(n)) open = false; };
    const resize = () => void place();
    const gone = () => { open = false; };
    const focus = (e: FocusEvent) => { const n = e.target as Node; if (!btn?.contains(n) && !pop?.contains(n)) open = false; };
    window.addEventListener('keydown', key, true);
    document.addEventListener('scroll', gone, true);
    document.addEventListener('focusin', focus, true);
    document.addEventListener('pointerdown', press, true);
    window.addEventListener('resize', resize);
    return () => { window.removeEventListener('keydown', key, true); document.removeEventListener('scroll', gone, true); document.removeEventListener('focusin', focus, true); document.removeEventListener('pointerdown', press, true); window.removeEventListener('resize', resize); };
  });
</script>

<button type="button" class={cls} bind:this={btn} aria-expanded={open} aria-haspopup="dialog" aria-controls={open ? uid : undefined} aria-label={t('editor.showAll')} title={t('editor.showAll')} onclick={toggle}><Icon name="chevron-down" size={12} /></button>
{#if open}
  <span class="kc-pop" id={uid} use:portal bind:this={pop} role="dialog" aria-label={t('editor.fullText')} style:left={`${pos.left}${PX}`} style:top={`${pos.top}${PX}`}><Keycaps fit {strokes} /></span>
{/if}
