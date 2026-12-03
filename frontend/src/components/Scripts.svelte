<script lang="ts">
  import Icon from './Icon.svelte';
  import type { AppStore } from '../lib/store.svelte';
  import { runModeLabel } from '../lib/format';
  import Toggle from './Toggle.svelte';
  import Keycaps from './Keycaps.svelte';
  import { strokesOfLabel } from '../lib/keycaps';
  import { errorMessage, t } from '../i18n';
  let { store }: { store: AppStore } = $props();

  const active = $derived(store.state?.global_active ?? false);
  const sub = $derived(
    !active ? t('main.statusInactive') : store.state?.running_name ? t('main.statusRunning', { name: store.state.running_name }) : t('main.statusReady'),
  );
  const elevated = $derived(store.boot?.elevated === true);
  const globalKey = $derived(strokesOfLabel(store.settings?.global_hotkey, t('common.none')));
  const failed = $derived(Object.keys(store.unsaved).length);
</script>

<div class="page-head">
  <div><h1>{t('main.title')}</h1><p>{t('main.tagline')}</p></div>
  <button class="primary" onclick={() => store.openNew()}><Icon name="plus" />{t('common.new')}</button>
</div>

<div class="card status">
  <span class="dot" class:on={active}></span>
  <div class="st-text"><strong>{t('main.globalActive')}</strong><div class="muted hint ellip" title={sub}>{sub}</div></div>
  <Toggle checked={active} label={t('main.globalActive')} onchange={(v) => store.setGlobalActive(v)} />
  <span class="muted gk" data-testid="global-hotkey">{t('main.globalToggle')} <Keycaps fit strokes={globalKey} placeholder={t('common.notSet')} /></span>
  <span class="spacer"></span>
  <span class="muted lk-m" role="img" title={store.state?.mouse_locked ? t('main.mouseLocked') : t('main.mouseUnlocked')} aria-label={store.state?.mouse_locked ? t('main.mouseLocked') : t('main.mouseUnlocked')}>
    <Icon name="mouse" /><span class="lock-state">{store.state?.mouse_locked ? t('main.locked') : t('main.unlocked')}</span>
  </span>
  <span class="muted lk-k" role="img" title={store.state?.keyboard_locked ? t('main.keyboardLocked') : t('main.keyboardUnlocked')} aria-label={store.state?.keyboard_locked ? t('main.keyboardLocked') : t('main.keyboardUnlocked')}>
    <Icon name="keyboard" /><span class="lock-state">{store.state?.keyboard_locked ? t('main.locked') : t('main.unlocked')}</span>
  </span>
  <span class="muted lk-a" data-testid="admin-status" data-elevated={elevated} role="img" aria-label={elevated ? t('main.adminOnLabel') : t('main.adminOffLabel')}>
    <Icon name={elevated ? 'shield-check' : 'shield-alert'} /><span class="admin-state"><span class:off={!elevated} aria-hidden={!elevated}>{t('main.adminOn')}</span><span class:off={elevated} aria-hidden={elevated}>{t('main.adminOff')}</span></span>
  </span>
  <span class="muted hint ellip admin-hint" data-testid="admin-hint" title={elevated ? t('main.adminHintOn') : t('main.adminHintOff')}>{elevated ? t('main.adminHintOn') : t('main.adminHintOff')}</span>
</div>

<div class="toolbar">
  <h2>{t('main.libraryTitle')}</h2>
  <span class="spacer"></span>
  <button disabled={!store.selected} onclick={() => store.openEditor()}><Icon name="pencil" />{t('common.edit')}</button>
  <button disabled={!store.selected} onclick={() => store.cloneSelected()}><Icon name="copy" />{t('main.cloneScript')}</button>
  <button disabled={!store.selected} onclick={() => store.requestDelete()}><Icon name="trash-2" />{t('common.delete')}</button>
</div>


{#if store.scripts.length === 0}
  <div class="card empty">
    <h2>{t('main.noScripts')}</h2>
    <p>{t('main.noScriptsHint')}</p>
    <button class="primary" onclick={() => store.openNew()}><Icon name="plus" />{t('common.new')}</button>
  </div>
{:else}
  <div class="card table" role="table" aria-label={t('main.libraryTitle')}>
    <div class="tr th" role="row"><span class="enabled-heading">{t('main.colEnabled')}</span><span>{t('main.colName')}</span><span>{t('main.colHotkey')}</span><span>{t('main.colMode')}</span></div>
    {#each store.rows as row (row.kind === 'group' ? 'g:' + row.group.name : row.script.id)}
      {#if row.kind === 'group'}
        <div class="tr group" role="row">
          <label class="hit">
            <input class="cb" type="checkbox" aria-label={t('main.enableAllIn', { name: row.group.name })}
              checked={row.checked} indeterminate={row.indeterminate}
              onchange={() => store.setGroupEnabled(row.group.name, !row.checked)} />
          </label>
          <span>
            <button class="chev" aria-expanded={!row.collapsed} aria-label={t(row.collapsed ? 'main.expandGroup' : 'main.collapseGroup', { name: row.group.name })}
              title={t(row.collapsed ? 'main.expandGroup' : 'main.collapseGroup', { name: row.group.name })}
              onclick={() => store.toggleCollapsed(row.group.name)}><Icon name={row.collapsed ? 'chevron-right' : 'chevron-down'} size={12} /></button>{row.group.name}<small>{t('main.scriptCount', { n: row.group.count })}</small>
          </span>
          <span></span><span></span>
        </div>
      {:else}
        {@const sc = row.script}
        <div class="tr row" class:selected={store.selectedId === sc.id} role="row" tabindex="0"
          onclick={(e) => { if (!(e.target as Element).closest('.hit')) store.select(sc.id); }} ondblclick={() => store.openEditor(sc.id)}
          onkeydown={(e) => { if (e.target !== e.currentTarget) return; if (e.key === 'Enter') store.openEditor(sc.id); else if (e.key === ' ') { e.preventDefault(); store.select(sc.id); } }}>
          <label class="hit"><input class="cb" type="checkbox" aria-label={t('main.enableScript', { name: sc.name })} checked={sc.enabled}
            onclick={(e) => e.stopPropagation()} onchange={(e) => store.setEnabled(sc.id, e.currentTarget.checked)} /></label>
          <span class="name" class:tree={row.grouped}>
            {sc.name}
            {#if store.unsaved[sc.id]}
              <span class="badge-unsaved" title={errorMessage(store.unsaved[sc.id])}>{t('main.unsaved')}</span>
              <button class="link" onclick={(e) => { e.stopPropagation(); store.retrySave(sc.id); }}><Icon name="refresh-cw" size={12} />{t('common.retry')}</button>
            {/if}
          </span>
          <span><Keycaps strokes={strokesOfLabel(sc.hotkey_label, t('common.none'))} placeholder={t('common.notSet')} /></span>
          <span class="muted">{runModeLabel(sc.run_mode)}</span>
        </div>
      {/if}
    {/each}
  </div>
  <div class="table-foot">
    <span>{t('main.summary', { n: store.scripts.length, enabled: store.enabledCount })}</span>
    <span class="spacer"></span>
    <span class="sel ellip" title={store.selected ? t('main.selected', { name: store.selected.name }) : undefined}>{#if store.selected}{t('main.selected', { name: store.selected.name })}{/if}</span>
    {#if store.selected}<Keycaps fit strokes={strokesOfLabel(store.selected.hotkey_label, t('common.none'))} placeholder={t('common.notSet')} />{/if}
    <span>{t('main.dblclickEdit')}</span>
  </div>
{/if}

<style>
  /* Match the checkbox hit target (22px wide, -3px inset) within its 32px column. */
  .enabled-heading { width: 22px; margin-left: -3px; text-align: center; white-space: nowrap; }
</style>
