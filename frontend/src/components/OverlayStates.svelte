<script lang="ts">
  import { t } from '../i18n';
  import type { AppStore, SettingResult } from '../lib/store.svelte';
  import type { OverlayProgressMode, OverlayStyleDTO } from '../api/types';
  import { OVERLAY_MAX_TEXT, STATUS_TEXT_FALLBACK, cleanOverlayText, isHex } from '../lib/overlayStyle';
  import { STATUS_COLOURS } from '../lib/overlayPreview';
  import OverlayPreview from './OverlayPreview.svelte';
  import TextSetting from './TextSetting.svelte';
  import Toggle from './Toggle.svelte';
  import Icon from './Icon.svelte';
  let { store, st }: { store: AppStore; st: OverlayStyleDTO } = $props();

  type S = 'idle' | 'run' | 'disabled';
  type TextField = 'idle_text' | 'run_text' | 'disabled_text';
  type Colour = 'idle_text_color' | 'idle_background' | 'run_text_color' | 'run_background' | 'disabled_text_color' | 'disabled_background';
  async function commitText(field: TextField, raw: string | number): Promise<SettingResult> {
    const v = String(raw);
    if ([...v].length > OVERLAY_MAX_TEXT) return { ok: false, field };
    await store.setOverlayStyle({ [field]: cleanOverlayText(v) });
    return { ok: true };
  }
  async function commitHex(field: Colour, raw: string | number): Promise<SettingResult> {
    const v = String(raw).trim();
    if (!(v === '' || isHex(v))) return { ok: false, field };
    await store.setOverlayStyle({ [field]: v.toUpperCase() });
    return { ok: true };
  }
  const progress: { id: OverlayProgressMode; label: 'settings.progressOff' | 'settings.progressRing' | 'settings.progressPercent'; icon: 'x' | 'refresh-cw' | 'timer' }[] = [
    { id: '', label: 'settings.progressOff', icon: 'x' }, { id: 'ring', label: 'settings.progressRing', icon: 'refresh-cw' }, { id: 'percent', label: 'settings.progressPercent', icon: 'timer' },
  ];
  const colourRows: { k: 'text' | 'bg'; name: 'settings.textColour' | 'settings.stateBackground' }[] = [
    { k: 'text', name: 'settings.textColour' }, { k: 'bg', name: 'settings.stateBackground' },
  ];
  const sample = $derived(t('settings.previewScriptName'));
  const stateLabel = (s: S) => t(s === 'idle' ? 'settings.stateIdle' : s === 'run' ? 'settings.stateRunning' : 'settings.stateDisabled');
  const lbl = (s: S, f: string) => `${stateLabel(s)} – ${f}`;
  const colourOf = (s: S, k: 'text' | 'bg') => st[`${s}_${k === 'text' ? 'text_color' : 'background'}` as Colour];
  const fallbackOf = (s: S, k: 'text' | 'bg') =>
    k === 'bg' ? st.background : (st.text_color || STATUS_COLOURS[s === 'run' ? 'running' : s]);
</script>

<div class="ov-states" data-testid="overlay-states">
  <div class="setting-row sub"><div><strong>{t('settings.overlayStates')}</strong><p>{t('settings.overlayStatesDesc')}</p></div></div>
  {#each ['idle', 'run', 'disabled'] as const as s (s)}
    {@const textField = `${s}_text` as TextField}
    {@const textKey = `${s}_text_color` as Colour}
    {@const bgKey = `${s}_background` as Colour}
    <div class="state" data-testid={`state-${s}`}>
      <div class="state-head"><strong>{stateLabel(s)}</strong>
        <OverlayPreview style={st} phase={s === 'run' ? 'running' : s} animate name={sample} label={lbl(s, t('settings.preview'))} testid={`preview-${s}`} />
      </div>
      <div class="setting-row">
        <div><strong>{t('settings.stateText')}</strong><p>{t('settings.stateTextDesc', { max: OVERLAY_MAX_TEXT })}</p></div>
        <span class="ov-text"><TextSetting label={lbl(s, t('settings.stateText'))} value={st[textField]} commit={(v) => commitText(textField, v)} /></span>
      </div>
      {#each colourRows as { k, name } (k)}
        {@const key = k === 'text' ? textKey : bgKey}
        <div class="setting-row">
          <div><strong>{t(name)}</strong><p>{t('settings.stateColourDesc')}</p></div>
          <div class="ctl">
            <input type="color" aria-label={lbl(s, t(name))} value={(colourOf(s, k) || fallbackOf(s, k) || STATUS_TEXT_FALLBACK).toLowerCase()}
              oninput={(e) => store.setOverlayStyle({ [key]: e.currentTarget.value.toUpperCase() })} />
            <span class="ov-hex"><TextSetting label={lbl(s, `${t(name)} (hex)`)} placeholder={t('settings.autoColour')} value={colourOf(s, k)} commit={(v) => commitHex(key, v)} /></span>
          </div>
        </div>
      {/each}
      {#if s === 'run'}
        <div class="setting-row">
          <div><strong id="ov-show-name">{t('settings.showScriptName')}</strong><p>{t('settings.showScriptNameDesc')}</p></div>
          <Toggle checked={st.run_show_name} label={t('settings.showScriptName')} labelledby="ov-show-name" onchange={(v) => store.setOverlayStyle({ run_show_name: v })} />
        </div>
        <div class="setting-row">
          <div><strong>{t('settings.runProgress')}</strong><p>{t('settings.runProgressDesc')}</p></div>
          <div class="segments" role="radiogroup" aria-label={t('settings.runProgress')}>
            {#each progress as p (p.id)}
              <button role="radio" aria-checked={st.run_progress === p.id} class:chosen={st.run_progress === p.id}
                onclick={() => store.setOverlayStyle({ run_progress: p.id })}><Icon name={p.icon} size={13} />{t(p.label)}</button>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  {/each}
</div>

<style>
  .ov-states { border-top: 1px solid var(--line); }
  .state { border-top: 1px solid var(--line); }
  .state-head { display: flex; align-items: center; justify-content: space-between; gap: var(--gap); padding: var(--pad-y) var(--pad-x); flex-wrap: wrap; }
  .ov-states :global(.ov-text .input) { width: 160px; }
  .ov-states :global(.ov-hex .input) { width: 92px; font-family: var(--mono, monospace); }
  input[type='color'] { width: 32px; height: var(--ctl-h); padding: 0; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); }
</style>
