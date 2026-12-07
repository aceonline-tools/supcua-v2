<script lang="ts">
  import { untrack } from 'svelte';
  import { t } from '../i18n';
  import Icon from './Icon.svelte';
  import { strokesOfKey, strokesOfSequence } from '../lib/keycaps';
  import Keycaps from './Keycaps.svelte';
  import KeyCapture from './KeyCapture.svelte';
  import RecLabel from './RecLabel.svelte';
  import type { EditorStore } from '../lib/editor.svelte';
  import type { Action, ActionSpec } from '../api/types';
  import { DEFAULT_DELAY_MS, MAX_KEYS, formatSequence, parseStroke, sequenceOf, toKeyPressPayload, validateSequence, type KeyPressAction, type KeyStroke } from '../lib/keySequence';
  let { ed, label, captureKey, onnote, view = null }: { ed: EditorStore; label: string; captureKey: string; onnote: (text: string, bad: boolean) => void; view?: { action: Action; spec: ActionSpec; index: number; tail?: string } | null } = $props();
  // A read-only view renders the very same markup for an unselected row, so entering edit mode moves nothing.
  const ro = $derived(view !== null);
  const d = $derived(view ?? ed.actionDialog);
  const rec = (a: Action) => a as unknown as Record<string, unknown>;
  const type = $derived(d?.action.type ?? '');
  const kp = $derived(d?.action as KeyPressAction | undefined);
  let delayText = $state('');
  let seqText = $state('');
  let seqBad = $state(false);
  let seqOver = $state(false);
  let seenRev = 0;
  let seqEl = $state<HTMLInputElement>();
  let seenFor: object | null = null;
  const fmt = (a: KeyPressAction) => formatSequence(sequenceOf(a));
  $effect(() => {
    if (ro || !d || d.action.type !== 'key_press') return;
    const rev = ed.draftRev;
    if (seenFor !== d || seenRev !== rev) { seenFor = d; seenRev = rev; delayText = String((d.action as KeyPressAction).key_delay_ms ?? (ed.isFresh(d.index) ? ed.defaults.key_delay_ms : DEFAULT_DELAY_MS)); seqBad = false; seqOver = false; seqText = fmt(d.action as KeyPressAction); }
    const text = fmt(d.action as KeyPressAction);
    if (document.activeElement !== seqEl || ed.capturing === 'keys') { seqText = text; seqBad = false; seqOver = false; }
  });
  const shownDelay = $derived(ro && kp ? String(kp.key_delay_ms ?? DEFAULT_DELAY_MS) : delayText);
  const keyErrors = $derived(type === 'key_press' && kp ? validateSequence(sequenceOf(kp), delayText.trim() === '' ? NaN : Number(delayText)) : {});
  const invalid = $derived.by(() => {
    if (!d) return false;
    if (type === 'key_press') return seqBad || seqOver || !!keyErrors.keys || !!keyErrors.delay;
    return d.spec.params.some((p) => {
      if (p.kind === 'int') { const v = Number(rec(d.action)[p.name] ?? 0); return !Number.isInteger(v) || (p.min !== undefined && v < p.min) || (p.max !== undefined && v > p.max); }
      if (p.kind === 'script') return !d.action.script_id;
      if (p.name === 'key') return !d.action.key;
      return false;
    });
  });
  function parseSeq(text: string): KeyStroke[] | null {
    const parts = text.split(/\s*(?:,|→|->)\s*/).filter((x) => x.length);
    const out: KeyStroke[] = [];
    for (const part of parts) { const s = parseStroke(part); if (!s) return null; out.push(s); }
    return out;
  }
  function onSeq(text: string) {
    seqText = text;
    const keys = parseSeq(text);
    if (!keys || !kp) { seqBad = true; seqOver = false; return; }
    seqBad = false;
    if (keys.length > MAX_KEYS) { seqOver = true; return; }
    seqOver = false;
    kp.keys = keys;
    delete kp.key;
  }
  $effect(() => {
    if (ro) return;
    if (!d) { onnote('', false); return; }
    const recKeys = ed.capturing === 'keys';
    const snap = $state.snapshot(d.action) as Action;
    const bad = invalid;
    const hint = seqBad;
    const over = seqOver;
    const rnote = ed.recordNote;
    const next: Action = type === 'key_press' ? toKeyPressPayload(snap as KeyPressAction, sequenceOf(snap as KeyPressAction), Number(delayText)) : snap;
    untrack(() => {
      if (type === 'key_press' && over) onnote(t('editor.maximumKeys'), true);
      else if (type === 'key_press' && rnote) onnote(rnote, true);
      else if (type === 'key_press' && recKeys) onnote(t('editor.recordingKeys'), false);
      else if (type === 'key_press') onnote(keyErrors.keys ?? keyErrors.delay ?? (hint ? t('editor.unknownKeyHint') : t('editor.keyCount', { n: sequenceOf(snap as KeyPressAction).length, max: MAX_KEYS })), bad);
      else if (type === 'mouse_move') onnote(t('editor.capturePosition', { key: captureKey }), false);
      else onnote('', false);
    });
    if (bad) return;
    const base = untrack(() => ed.script?.actions[d.index]);
    if (base) {
      const was = $state.snapshot(base) as Action;
      const canon = was.type === 'key_press' ? toKeyPressPayload(was as KeyPressAction, sequenceOf(was as KeyPressAction), (was as KeyPressAction).key_delay_ms ?? DEFAULT_DELAY_MS) : was;
      if (JSON.stringify(was) === JSON.stringify(next) || JSON.stringify(canon) === JSON.stringify(next)) return;
    }
    untrack(() => void ed.commitInline(next));
  });
  let lastMouse = `${untrack(() => ed.mouse.x)},${untrack(() => ed.mouse.y)}`;
  $effect(() => {
    const key = `${ed.mouse.x},${ed.mouse.y}`;
    if (ro || key === lastMouse) return;
    lastMouse = key;
    untrack(() => { if (d && d.action.type === 'mouse_move') { d.action.x = ed.mouse.x; d.action.y = ed.mouse.y; } });
  });
</script>

{#if d}
  <div class={ro ? 'ea-view' : 'ea-inline'} role="group" aria-label={label} inert={ro}>
    <span class="ea-type">{label}</span>
    {#if type === 'key_press' && kp}
      <span class="ea-seqw">{#if ro}<span class="input ea-seqv"><Keycaps strokes={strokesOfSequence(sequenceOf(kp))} placeholder={t('common.notSet')} /></span>
      {:else}<input class="input ea-seq" class:invalid={seqBad || seqOver || !!keyErrors.keys} data-first bind:this={seqEl} value={seqText} title={seqText} placeholder={t('editor.seqPlaceholder')} aria-label={t('editor.keySequence')} aria-invalid={seqBad || seqOver || !!keyErrors.keys}
        oninput={(e) => onSeq(e.currentTarget.value)} onblur={() => { seqText = fmt(kp); seqBad = false; seqOver = false; }} />{/if}
        <span class="ea-recstat" class:off={ro || ed.capturing !== 'keys'} role="status" aria-live="polite"><i class="rec-dot" title={t('common.recording')}></i><span class="sr-only">{t('common.recording')}</span></span></span>
      <button type="button" class="hk-rec-btn ea-rec" class:ro-off={ro} aria-label={ed.capturing === 'keys' ? t('editor.saveRecordingAria') : t('editor.recordKeys')} disabled={ed.capturing !== 'keys' && sequenceOf(kp).length >= MAX_KEYS}
        onclick={() => (ed.capturing === 'keys' ? ed.finishRecording() : ed.startKeyRecording())}><Icon name={ed.capturing === 'keys' ? 'check' : 'keyboard'} size={14} /><RecLabel idle={t('common.record')} alt={t('editor.saveRecording')} active={ed.capturing === 'keys'} /></button>
      <span class="ea-dgrp" class:off={sequenceOf(kp).length < 2}><span class="muted ea-dlbl"><Icon name="timer" size={14} /><span class="dl-full">{t('editor.keyDelayLabel')}</span><span class="dl-short">{t('editor.keyDelayShort')}</span></span>{#if ro}<span class="input ea-numv">{shownDelay}</span>{:else}<input class="input ea-num" class:invalid={!!keyErrors.delay} type="number" min="0" max="5000" aria-label={t('editor.keyDelay')} title={t('editor.keyDelay')} onfocus={(e) => e.currentTarget.select()} value={shownDelay} oninput={(e) => (delayText = e.currentTarget.value)} onchange={(e) => { const v = e.currentTarget.value.trim() === '' ? NaN : Number(e.currentTarget.value); if (!validateSequence([{ key: 'a', mods: [] }], v).delay) { if (kp) kp.key_delay_ms = v; ed.rememberKeyDelay(v); } }} />{/if}<span class="muted">{t('editor.ms')}</span></span>
    {:else}
      {#each d.spec.params as p (p.name)}
        {#if p.kind === 'bool'}
          <label class="ea-chk">{#if ro}<span class="cbv">{rec(d.action)[p.name] ? '✓' : ''}</span>{:else}<input class="cb" type="checkbox" data-first checked={!!rec(d.action)[p.name]} onchange={(e) => (rec(d.action)[p.name] = e.currentTarget.checked)} />{/if}{t('editor.paramusefoundposition').replace(/\s*[:：]\s*$/, '')}</label>
        {:else if p.kind === 'script'}
          {@const sid = d.action.script_id ?? ''}
          {#if ro}<span class="input ea-scrv" class:ea-miss={ed.scriptMissing(sid)} class:ea-ph={!sid}>{ed.scriptName(sid)}</span>
          {:else}<select class="input ea-scr" class:invalid={!sid} data-first aria-label={t('editor.scriptPicker')} aria-invalid={!sid} onchange={(e) => (d.action.script_id = e.currentTarget.value)}>
            {#if !sid}<option value="" selected disabled>{t('editor.scriptChoose')}</option>{/if}
            {#if ed.scriptMissing(sid)}<option value={sid} selected>{t('editor.scriptMissing')}</option>{/if}
            {#each ed.scriptChoices(sid) as s (s.id)}<option value={s.id} selected={s.id === sid}>{s.name}</option>{/each}
          </select>{/if}
        {:else if p.name === 'key'}
          <KeyCapture first label={t('editor.key')} strokes={strokesOfKey(d.action.key)} placeholder={t('editor.clickKey')} invalid={!d.action.key} capturing={!ro && ed.capturing === 'key'}
            onstart={() => ed.startKeyCapture()} oncancel={() => ed.cancelCapture()} />
        {:else}
          <span class="muted ea-lbl">{p.name === 'ms' || p.name === 'count' ? '' : t(p.name === 'x' ? 'editor.paramx' : p.name === 'y' ? 'editor.paramy' : 'editor.paramtimeoutms').replace(/\s*\(ms\)/, '')}</span>
          {#if ro}<span class="input ea-numv">{Number(rec(d.action)[p.name] ?? 0)}</span>
          {:else}<input class="input ea-num" class:invalid={!Number.isInteger(Number(rec(d.action)[p.name] ?? 0)) || (p.min !== undefined && Number(rec(d.action)[p.name]) < p.min) || (p.max !== undefined && Number(rec(d.action)[p.name]) > p.max)} data-first type="number" min={p.min} max={p.max} onfocus={(e) => e.currentTarget.select()} aria-label={p.name === 'ms' ? t('editor.paramms') : p.name === 'count' ? t('editor.paramcount') : p.name}
            value={Number(rec(d.action)[p.name] ?? 0)} oninput={(e) => (rec(d.action)[p.name] = e.currentTarget.valueAsNumber)} />{/if}
          {#if p.name === 'count'}<span class="muted ellip" class:ro-off={ro && Number(rec(d.action)[p.name] ?? 0) !== 0}>{ro ? '∞' : t('editor.zeroInfinite')}</span>
          {:else if p.name !== 'x' && p.name !== 'y'}<span class="muted">{t('editor.ms')}</span>{/if}
        {/if}
      {/each}
    {/if}
    {#if view?.tail}<span class="muted ellip">{view.tail}</span>{/if}
  </div>
{/if}
