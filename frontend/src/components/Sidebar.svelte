<script lang="ts">
  import Icon from './Icon.svelte';
  import type { AppStore } from '../lib/store.svelte';
  import { t } from '../i18n';
  let { store }: { store: AppStore } = $props();
  const onScripts = $derived(store.route.name === 'scripts');
  const collapsed = $derived(store.sidebarCollapsed);
</script>

<aside class="sidebar" class:collapsed>
  <button class="side-toggle" aria-label={collapsed ? t('main.expandSidebar') : t('main.collapseSidebar')} aria-expanded={!collapsed}
    title={collapsed ? t('main.expandSidebar') : t('main.collapseSidebar')} onclick={() => store.setSidebarCollapsed(!collapsed)}><Icon name={collapsed ? 'panel-left-open' : 'panel-left-close'} size={16} /></button>
  {#if !collapsed}
    <div class="brand">supcua</div>
    <div class="subtitle">{t('main.subtitle')}</div>
  {/if}
  <nav>
    <button data-testid="nav-scripts" class="nav" class:active={onScripts} aria-current={onScripts ? 'page' : undefined} aria-label={t('main.title')} title={t('main.title')} onclick={() => store.go({ name: 'scripts' })}><Icon name="list" size={16} />{#if !collapsed}{t('main.title')}{/if}</button>
    <button data-testid="nav-settings" class="nav" class:active={store.route.name === 'settings'} aria-current={store.route.name === 'settings' ? 'page' : undefined} aria-label={t('main.navSettings')} title={t('main.navSettings')} onclick={() => store.go({ name: 'settings' })}><Icon name="settings" size={16} />{#if !collapsed}{t('main.navSettings')}{/if}</button>
  </nav>
  <div class="spacer"></div>
  {#if !collapsed}
    <footer>
      {t('main.globalToggle')} &nbsp; <kbd>{store.settings?.global_hotkey ?? ''}</kbd><br />
      supcua-v2 · {store.boot?.version ?? ''}
    </footer>
  {/if}
</aside>
