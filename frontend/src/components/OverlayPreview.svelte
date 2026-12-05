<script lang="ts">
  import type { OverlayStyleDTO } from '../api/types';
  import { NATIVE_FONT_CSS, NATIVE_PCT_WIDTH, previewLayout, previewLook, type PreviewState } from '../lib/overlayPreview';
  import { demoInput, newProgressDisplay, stepProgress } from '../lib/progressDisplay';
  let { style, phase, name, label, fraction: staticFraction = 0.62, animate = false, testid }: {
    style: OverlayStyleDTO; phase: PreviewState; name: string; label: string; fraction?: number; animate?: boolean; testid?: string;
  } = $props();

  // With `animate`, the ring replays a very fast script through the same eased model as the native overlay.
  let demoFraction = $state(0);
  let demoShow = $state(true);
  const reduced = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  const running = $derived(animate && !reduced && phase === 'running' && style.run_progress !== '');
  const shownPhase = $derived<PreviewState>(running && !demoShow ? 'idle' : phase);
  $effect(() => {
    if (!running) return;
    const model = newProgressDisplay();
    const t0 = performance.now();
    const tick = () => {
      const t = performance.now() - t0;
      const r = stepProgress(model, t, demoInput(t));
      demoFraction = r.fraction; demoShow = r.show;
    };
    tick();
    const id = setInterval(tick, 40);
    return () => clearInterval(id);
  });
  const fraction = $derived(running ? demoFraction : staticFraction);

  const look = $derived(previewLook(style, shownPhase, name));
  const pct = $derived(`${Math.floor(fraction * 100)}%`);
  const lay = $derived(previewLayout(style.width, style.height, look.progress, look.progress === 'percent' ? NATIVE_PCT_WIDTH : 0, look.glyph));
  const r = $derived(lay.d / 2);
  const th = $derived(Math.max(2, r / 4));
  const circ = $derived(2 * Math.PI * (r - th / 2));
</script>

<div class="stage" role="img" aria-label={label} data-testid={testid}>
  <div class="ov" data-state={shownPhase} data-text={look.text} data-bg={look.background} data-colour={look.colour} data-progress={look.progress} data-glyph={look.glyph}
    style:--native-font={NATIVE_FONT_CSS} style:--w={style.width} style:--h={style.height} style:--r={style.radius} style:opacity={style.opacity} style:color={look.colour}>
    <div class="bg" style:background={look.background} style:opacity={style.background_opacity}></div>
    {#if lay.d > 0}
      <svg class="ind" width={lay.d} height={lay.d} style:--x={lay.cx - r} style:--y={lay.cy - r} viewBox="0 0 {lay.d} {lay.d}" aria-hidden="true" data-testid="preview-indicator">
        {#if look.glyph === 'idle'}
          <circle cx={r} cy={r} r={r - th / 2} fill="none" stroke="currentColor" stroke-opacity="0.24" stroke-width={th} />
          <circle cx={r} cy={r} r={r * 0.5} fill="currentColor" data-testid="preview-glyph-idle" />
        {:else if look.glyph === 'disabled'}
          <circle cx={r} cy={r} r={r - th / 2} fill="none" stroke="currentColor" stroke-opacity="0.55" stroke-width={th} />
          <line x1={r - r * 0.7} y1={r + r * 0.7} x2={r + r * 0.7} y2={r - r * 0.7} stroke="currentColor" stroke-width={th} stroke-linecap="round" data-testid="preview-glyph-disabled" />
        {:else if look.progress === 'ring'}
          <circle cx={r} cy={r} r={r - th / 2} fill="none" stroke="currentColor" stroke-opacity="0.31" stroke-width={th} />
          <circle cx={r} cy={r} r={r - th / 2} fill="none" stroke="currentColor" stroke-width={th} stroke-dasharray="{circ * fraction} {circ}"
            transform="rotate(-90 {r} {r})" data-testid="preview-arc" />
        {:else}
          <circle cx={r} cy={r} r={r - th / 2} fill="none" stroke="currentColor" stroke-opacity="0.24" stroke-width={th} />
          <circle class="spin" cx={r} cy={r} r={r - th / 2} fill="none" stroke="currentColor" stroke-width={th} stroke-dasharray="{circ * 0.75} {circ}"
            style:--o={r} />
        {/if}
      </svg>
    {/if}
    <span class="txt" style:--l={lay.textLeft} style:--rt={style.width - lay.textRight} data-testid="preview-text">{look.text}</span>
    {#if lay.pctWidth > 0}<span class="pct" style:--pw={lay.pctWidth} data-testid="preview-pct">{pct}</span>{/if}
  </div>
</div>

<style>
  .stage { display: inline-flex; padding: 10px; border: 1px solid var(--line); border-radius: var(--radius); background: repeating-conic-gradient(#fff 0% 25%, #bbb 0% 50%) 0 0 / 14px 14px; }
  .ov { width: calc(var(--w) * 1px); height: calc(var(--h) * 1px); border-radius: calc(var(--r) * 1px); position: relative; overflow: hidden; font: var(--native-font); }
  .bg { position: absolute; inset: 0; }
  .txt { left: calc(var(--l) * 1px); right: calc(var(--rt) * 1px); line-height: calc(var(--h) * 1px); position: absolute; top: 0; display: block; text-align: center; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .pct { width: calc(var(--pw) * 1px); position: absolute; right: 6px; top: 0; bottom: 0; display: flex; align-items: center; justify-content: flex-end; font-variant-numeric: tabular-nums; }
  .ind { position: absolute; left: calc(var(--x) * 1px); top: calc(var(--y) * 1px); }
  .spin { transform-origin: calc(var(--o) * 1px) calc(var(--o) * 1px); }
  .spin { animation: ov-spin 0.9s linear infinite; }
  @keyframes ov-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
</style>
