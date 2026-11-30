<script lang="ts">
  import { t } from '../i18n';
  import Icon from './Icon.svelte';
  import { KEY_NAMES, MAX_KEYS, MAX_DELAY_MS, formatStroke, formatSequence, parseStroke, type KeyErrors, type KeyStroke } from '../lib/keySequence';
  let { keys, delay, errors, recording, note, onkeys, ondelay, onrecord, onstop, first = $bindable() }: {
    first?: HTMLElement;
    keys: KeyStroke[]; delay: string; errors: KeyErrors; recording: boolean; note: string;
    onkeys: (k: KeyStroke[]) => void; ondelay: (v: string) => void; onrecord: () => void; onstop: () => void;
  } = $props();
  let typed = $state('');
  let typedBad = $state(false);
  const full = $derived(keys.length >= MAX_KEYS);

  function add() {
    const s = parseStroke(typed);
    if (!s || full) { typedBad = true; return; }
    typedBad = false;
    typed = '';
    onkeys([...keys, s]);
  }
  const remove = (i: number) => onkeys(keys.filter((_, j) => j !== i));
  function move(i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= keys.length) return;
    const out = [...keys];
    [out[i], out[j]] = [out[j], out[i]];
    onkeys(out);
  }
</script>

<div class="keyseq">
  <div class="seq-preview input full" aria-label={t('editor.keySequence')}>{#if keys.length}<kbd title={formatSequence(keys)}>{formatSequence(keys)}</kbd>{:else}<span class="muted">{t('editor.noKeys')}</span>{/if}</div>
  <ol class="chips" aria-label={t('editor.keys')}>
    {#each keys as k, i (i)}
      <li class="chip"><span class="num">{i + 1}</span><kbd>{formatStroke(k)}</kbd>
        <button type="button" class="link" aria-label={t('editor.moveKeyUp', { key: formatStroke(k) })} disabled={i === 0} onclick={() => move(i, -1)}><Icon name="arrow-up" size={12} /></button>
        <button type="button" class="link" aria-label={t('editor.moveKeyDown', { key: formatStroke(k) })} disabled={i === keys.length - 1} onclick={() => move(i, 1)}><Icon name="arrow-down" size={12} /></button>
        <button type="button" class="link" aria-label={t('editor.removeKey', { key: formatStroke(k) })} onclick={() => remove(i)}><Icon name="x" size={12} /></button>
      </li>
    {/each}
  </ol>
  <div class="inline">
    {#if recording}
      <button type="button" class="input hk-field capturing" aria-label={t('editor.stopRecording')} onclick={onstop}><Icon name="circle-stop" /><span class="accent">{t('editor.recording')}</span></button>
    {:else}
      <button type="button" aria-label={t('editor.recordKeys')} disabled={full} onclick={onrecord}><Icon name="keyboard" />{t('common.record')}</button>
    {/if}
  </div>
  <div class="inline">
    <input class="input" type="text" list="key-names" bind:this={first} placeholder={t('editor.keyExample')} aria-label={t('editor.addKey')} aria-invalid={typedBad}
      bind:value={typed} oninput={() => (typedBad = false)}
      onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); add(); } }} />
    <datalist id="key-names">{#each KEY_NAMES as n (n)}<option value={n}></option>{/each}</datalist>
    <button type="button" aria-label={t('editor.addTypedKey')} disabled={full} onclick={add}><Icon name="plus" />{t('common.add')}</button>
  </div>
  <div class="msg-slot two">
    {#if typedBad}<div class="error small" role="alert">{t('editor.unknownKeyHint')}</div>{/if}
    {#if note}<div class="muted small" role="status">{note}</div>{/if}
    {#if errors.keys}<div class="error small" role="alert">{errors.keys}</div>{/if}
  </div>
  <div class="field"><label for="ap-key-delay">{t('editor.keyDelay')}</label>
    <input id="ap-key-delay" class="input" type="number" min="0" max={MAX_DELAY_MS} step="1" value={delay}
      aria-invalid={!!errors.delay} oninput={(e) => ondelay(e.currentTarget.value)} /></div>
  <div class="msg-slot one">{#if errors.delay}<div class="error small" role="alert">{errors.delay}</div>{/if}</div>
  <div class="muted small count">{t('editor.keyCount', { n: keys.length, max: MAX_KEYS })}</div>
</div>

<style>
  .keyseq { display: flex; flex-direction: column; gap: 8px; }
  .chips { display: flex; flex-wrap: wrap; align-content: flex-start; gap: 6px; list-style: none; margin: 0; padding: 0; height: 66px; overflow-y: auto; scrollbar-gutter: stable; }
  .keyseq > * { min-width: 0; }
  .count { height: 32px; overflow: hidden; }
  .seq-preview { height: 24px; display: flex; align-items: center; overflow: hidden; }
  .seq-preview kbd { display: block; min-width: 0; padding: 0 4px; max-width: 100%; overflow: hidden; text-overflow: ellipsis; }
  .chip { display: inline-flex; align-items: center; gap: 4px; padding: 2px 6px; border: 1px solid var(--border, #8884); border-radius: 6px; }
  .num { opacity: 0.6; font-size: 11px; }
  .error { color: var(--danger, #d33); }
</style>
