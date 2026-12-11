<script lang="ts">
  import type { AppStore } from './lib/store.svelte';
  import Icon from './components/Icon.svelte';
  import Sidebar from './components/Sidebar.svelte';
  import Scripts from './components/Scripts.svelte';
  import Settings from './components/Settings.svelte';
  import LicenseScreen from './components/LicenseScreen.svelte';
  import UpdateDialog from './components/UpdateDialog.svelte';
  import DeleteDialog from './components/DeleteDialog.svelte';
  import { errorMessage, t } from './i18n';

  let { store, copy }: { store: AppStore; copy: (text: string) => Promise<void> } = $props();
  const failed = $derived(Object.keys(store.unsaved).length);
  let hideUnsaved = $state(false);
  const showUnsaved = $derived(failed > 0 && !hideUnsaved && store.loaded && store.route.name === 'scripts');
  let seq = 0;
  let errSeq = $state(0);
  let unsSeq = $state(0);
  let notices = $state<HTMLElement>();
  const runFail = $derived(store.state?.last_error ?? null);
  const runKey = $derived(runFail ? `${runFail.script}|${runFail.code}|${runFail.detail}` : '');
  let hideRun = $state(false);
  const failures = $derived(store.state?.hotkey_failures ?? []);
  const failKey = $derived(failures.map((f) => `${f.kind}|${f.scriptId ?? ''}|${f.field}|${f.display}|${f.reason ?? ''}|${f.also?.display ?? ''}`).join(','));
  let hideFail = $state(false);
  let failSeq = $state(0);
  const FAIL_SHOWN = 3;
  const failLabel = (f: { field: (typeof failures)[number]['field'] }) => t(({ toggle_hotkey: 'editor.saveToggleHotkey', start_hotkey: 'editor.saveStartHotkey', stop_hotkey: 'editor.saveStopHotkey', global_hotkey: 'settings.globalHotkey', overlay_hotkey: 'settings.overlayHotkey', capture_hotkey: 'settings.captureHotkey', chord_hook: 'settings.hotkeyNotAllowed' } as const)[f.field]);
  const alsoText = (a: NonNullable<(typeof failures)[number]['also']>) => a.kind === 'script'
    ? t('main.hotkeyAlsoScript', { name: a.name ?? '', field: failLabel(a), hotkey: a.display })
    : t('main.hotkeyAlsoApp', { field: failLabel(a), hotkey: a.display });
  const failText = (f: (typeof failures)[number]) => f.field === 'chord_hook' ? t('main.hotkeyChordHookDown') : f.reason === 'overlap' && f.also
    ? (f.kind === 'script' ? t('main.hotkeyOverlapScript', { name: f.name ?? '', field: failLabel(f), hotkey: f.display, other: alsoText(f.also) }) : t('main.hotkeyOverlapApp', { field: failLabel(f), hotkey: f.display, other: alsoText(f.also) }))
    : f.kind === 'script'
    ? t('main.hotkeyFailScript', { name: f.name ?? '', field: failLabel(f), hotkey: f.display })
    : t('main.hotkeyFailApp', { field: failLabel(f), hotkey: f.display });
  $effect(() => { if (failKey) { hideFail = false; failSeq = ++seq; } });
  let runSeq = $state(0);
  const runFailText = $derived(!runFail ? '' : runFail.code === 'missing_script' ? t('main.runFailMissing', { script: runFail.script })
    : runFail.code === 'script_cycle' ? t('main.runFailCycle', { script: runFail.script, detail: runFail.detail })
    : runFail.code === 'script_depth' ? t('main.runFailDepth', { script: runFail.script, detail: runFail.detail })
    : t('main.runFailOther', { script: runFail.script, detail: runFail.detail }));
  $effect(() => { if (runKey) { hideRun = false; runSeq = ++seq; } });
  $effect(() => { if (store.error) errSeq = ++seq; });
  $effect(() => { if (failed > 0) { hideUnsaved = false; unsSeq = ++seq; } });
  $effect(() => {
    const el = notices;
    if (!el) { document.documentElement.style.removeProperty('--notice-h'); return; }
    const root = document.documentElement;
    const size = () => root.style.setProperty('--notice-h', `${el.offsetHeight + 12}px`);
    size();
    const ro = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(size);
    ro?.observe(el);
    const mo = new MutationObserver(() => { el.inert = !!document.querySelector('.modal-back'); });
    mo.observe(document.body, { childList: true, subtree: true });
    el.inert = !!document.querySelector('.modal-back');
    return () => { ro?.disconnect(); mo.disconnect(); root.style.removeProperty('--notice-h'); };
  });
</script>

<div class="main-content" class:editor-blocked={!store.mainEnabled}>
{#if store.boot?.mode === 'notLicensed'}
  <LicenseScreen {store} {copy} />
{:else}
<div class="app">
  <div class="shell" class:collapsed={store.sidebarCollapsed}>
    <Sidebar {store} />
    <main>
      {#if !store.loaded}
        <p class="muted">{t('common.loading')}</p>
      {:else if store.route.name === 'settings'}
        <Settings {store} />
      {:else}
        <Scripts {store} />
      {/if}
    </main>
  </div>
  {#if store.error || showUnsaved || (runFail && !hideRun) || (failures.length > 0 && !hideFail)}
    <div class="notices" role="region" aria-label={t('main.notifications')} bind:this={notices}>
      {#if showUnsaved}
        <div class="banner" role="alert" style:order={unsSeq}>{t('main.changesNotSaved', { n: failed })}<button onclick={() => (hideUnsaved = true)}><Icon name="x" />{t('common.dismiss')}</button></div>
      {/if}
      {#if failures.length > 0 && !hideFail}
        <div class="banner" role="alert" data-testid="hotkey-failures" style:order={failSeq}>
          <span>{#each failures.slice(0, FAIL_SHOWN) as f}<span class="hk-fail">{failText(f)}</span> {/each}{#if failures.length > FAIL_SHOWN}<span class="hk-fail">{t('main.hotkeyFailMore', { n: failures.length - FAIL_SHOWN })}</span>{/if}</span>
          <button onclick={() => (hideFail = true)}><Icon name="x" />{t('common.dismiss')}</button>
        </div>
      {/if}
      {#if runFail && !hideRun}
        <div class="banner" role="alert" style:order={runSeq}>{runFailText}<button onclick={() => (hideRun = true)}><Icon name="x" />{t('common.dismiss')}</button></div>
      {/if}
      {#if store.error}
        <div class="banner" role="alert" style:order={errSeq}>{errorMessage(store.error)}<button onclick={() => (store.error = null)}><Icon name="x" />{t('common.dismiss')}</button></div>
      {/if}
    </div>
  {/if}
  <DeleteDialog {store} />
  <UpdateDialog {store} />
</div>
{/if}

</div>
