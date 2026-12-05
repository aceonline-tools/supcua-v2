<script lang="ts">
  import { t } from '../i18n';
  import type { AppStore } from '../lib/store.svelte';
  import type { ThemeSetting } from '../api/types';
  import Icon from './Icon.svelte';
  import type { IconName } from '../lib/icons';
  import Toggle from './Toggle.svelte';
  import HotkeyRecorder from './HotkeyRecorder.svelte';
  import TextSetting from './TextSetting.svelte';
  import ProcessPicker from './ProcessPicker.svelte';
  import OverlayStyle from './OverlayStyle.svelte';
  import LanguageSetting from './LanguageSetting.svelte';
  let { store }: { store: AppStore } = $props();

  const themes: { id: ThemeSetting; label: 'settings.dark' | 'settings.light' | 'settings.system'; icon: IconName }[] = [
    { id: 'dark', label: 'settings.dark', icon: 'moon' }, { id: 'light', label: 'settings.light', icon: 'sun' }, { id: 'system', label: 'settings.system', icon: 'monitor' },
  ];
  const cfg = $derived(store.settings);
  const aa = $derived(store.state?.auto_active);
  const ov = $derived(store.state?.overlay);
  const uc = $derived(store.updateCheck);
  const errText = $derived( { offline: t('settings.offline'), rate_limited: t('settings.rateLimited'), other: t('settings.updateError'), stale: t('error.update_stale') });
  const updText = $derived(
    uc.phase === 'checking' ? t('settings.checking')
    : uc.phase === 'up_to_date' ? t('settings.upToDate', { current: uc.current })
    : uc.phase === 'available' ? t('settings.updateAvailable', { tag: uc.tag })
    : uc.phase === 'applying' ? t('settings.updateInstalling', { tag: uc.tag, pct: uc.pct })
    : uc.phase === 'error' ? errText[uc.kind]
    : '');
</script>

<div class="page-head"><div><h1>{t('main.navSettings')}</h1><p>{t('settings.subtitle')}</p></div></div>

<div class="card settings-card">
  <div class="section-title"><h2><Icon name="sun" size={14} /><span>{t('settings.appearance')}</span></h2></div>
  <div class="setting-row">
    <div><strong>{t('settings.theme')}</strong><p>{t('settings.themeDesc')}</p></div>
    <div class="segments" role="radiogroup" aria-label={t('settings.theme')}>
      {#each themes as theme (theme.id)}
        <button role="radio" aria-checked={store.themeSetting === theme.id} class:chosen={store.themeSetting === theme.id}
          onclick={() => store.setTheme(theme.id)}><Icon name={theme.icon} size={13} />{t(theme.label)}</button>
      {/each}
    </div>
  </div>
  <LanguageSetting {store} />
</div>

{#if aa}
  <div class="card settings-card">
    <div class="section-title"><h2><Icon name="locate-fixed" size={14} /><span>{t('settings.gameFocus')}</span></h2></div>
    <div class="setting-row">
      <div><strong>{t('settings.autoActive')}</strong><p>{t('settings.autoActiveDesc')}</p></div>
      <Toggle checked={aa.enabled} label={t('settings.autoActive')} onchange={(v) => store.setAutoActive({ enabled: v })} />
    </div>
    <div class="setting-row">
      <div><strong>{t('settings.processName')}</strong><p>{t('settings.processDesc')}</p></div>
      <ProcessPicker {store} value={aa.process_name} />
    </div>
  </div>
{/if}

{#if ov}
  <div class="card settings-card">
    <div class="section-title"><h2><Icon name="monitor" size={14} /><span>{t('settings.overlay')}</span></h2></div>
    <div class="setting-row">
      <div><strong>{t('settings.overlayEnabled')}</strong><p>{t('settings.overlayDesc')}</p></div>
      <Toggle checked={ov.enabled} label={t('settings.overlayEnabled')} onchange={(v) => store.setOverlay({ enabled: v })} />
    </div>
    <div class="setting-row">
      <div><strong>{t('settings.overlayVisible')}</strong></div>
      <Toggle checked={ov.visible} label={t('settings.overlayVisible')} disabled={!ov.enabled} onchange={(v) => store.setOverlay({ visible: v })} />
    </div>
    <div class="setting-row">
      <div><strong>{t('settings.overlayDraggable')}</strong></div>
      <Toggle checked={ov.draggable} label={t('settings.overlayDraggable')} disabled={!ov.enabled} onchange={(v) => store.setOverlay({ draggable: v })} />
    </div>
    {#if cfg}
      <div class="setting-row">
        <div><strong>{t('settings.overlayHotkey')}</strong></div>
        <HotkeyRecorder label={t('settings.overlayHotkey')} field="overlay_hotkey" value={cfg.overlay_hotkey} api={store.api} save={(d) => store.updateSettings({ overlay_hotkey: d })} />
      </div>
    {/if}
    <OverlayStyle {store} />
  </div>
{/if}

{#if cfg}
  <div class="card settings-card">
    <div class="section-title"><h2><Icon name="settings" size={14} /><span>{t('settings.configuration')}</span></h2></div>
    <div class="setting-row">
      <div><strong>{t('settings.globalHotkey')}</strong></div>
      <HotkeyRecorder label={t('settings.globalHotkey')} field="global_hotkey" value={cfg.global_hotkey} api={store.api} save={(d) => store.updateSettings({ global_hotkey: d })} />
    </div>
    <div class="setting-row">
      <div><strong>{t('settings.captureHotkey')}</strong><p>{t('settings.captureDesc')}</p></div>
      <HotkeyRecorder label={t('settings.captureHotkey')} field="capture_hotkey" value={cfg.capture_hotkey} api={store.api} save={(d) => store.updateSettings({ capture_hotkey: d })} />
    </div>
    <div class="setting-row">
      <div>
        <strong>{t('settings.keyDuration')}</strong><span class="tag" class:pending={store.restartPending.includes('key_press_duration_ms')}>{t('settings.afterRestart')}</span>
      </div>
      <TextSetting label={t('settings.keyDurationLabel')} numeric value={cfg.key_press_duration_ms} commit={(v) => store.updateSettings({ key_press_duration_ms: Number(v) })} />
    </div>
    <div class="setting-row">
      <div><strong>{t('settings.interScriptDelay')}</strong><p>{t('settings.interScriptDelayDesc')}</p></div>
      <TextSetting label={t('settings.interScriptDelayLabel')} numeric value={cfg.inter_script_delay_ms} commit={(v) => store.updateSettings({ inter_script_delay_ms: Number(v) })} />
    </div>
    <div class="setting-row">
      <div>
        <strong>{t('settings.scriptsDir')}</strong><span class="tag" class:pending={store.restartPending.includes('scripts_dir')}>{t('settings.restartRequired')}</span>
      </div>
      <TextSetting label={t('settings.scriptsDir')} value={cfg.scripts_dir} commit={(v) => store.updateSettings({ scripts_dir: String(v) })} />
    </div>
  </div>
{/if}

<div class="card settings-card">
  <div class="section-title"><h2><Icon name="key" size={14} /><span>{t('settings.license')}</span></h2></div>
  <div class="setting-row">
    <div><strong>{store.boot?.mode === 'main' ? t('settings.licensed') : t('settings.notLicensed')}</strong>
      <p>{t('settings.machineInfo', { mac: store.boot?.macs[0] ?? '—', version: store.boot?.version ?? '', runtime: store.boot?.runtimeVersion ?? '—' })}</p></div>
  </div>
  {#if store.boot?.mode === 'main'}
    <div class="setting-row">
      <div><strong>{t('settings.version')}</strong><p>{store.boot?.version ?? ''}</p></div>
      <div class="ctl upd-ctl">
        <span class="upd-status" class:upd-err={uc.phase === 'error'} role="status" aria-live="polite" title={updText}>{updText}</span>
        {#if uc.phase === 'available'}
          <button type="button" class="primary upd-btn" aria-label={t('settings.installUpdate')} onclick={() => store.installCheckedUpdate()}><Icon name="download" size={14} />{t('settings.install')}</button>
        {:else if uc.phase === 'applying'}
          <button type="button" class="upd-btn" aria-label={t('settings.installingUpdate')} disabled><Icon name="download" size={14} />{t('settings.installing')}</button>
        {:else}
          <button type="button" class="upd-btn" data-testid="check-updates" class:checking={uc.phase === 'checking'} aria-label={t('settings.checkUpdates')} disabled={uc.phase === 'checking'}
            onclick={() => store.checkForUpdates()}><Icon name="refresh-cw" size={14} />{uc.phase === 'checking' ? t('settings.checking') : t('settings.checkUpdates')}</button>
        {/if}
      </div>
    </div>
  {/if}
</div>
