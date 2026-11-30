<script lang="ts">
  import Icon from './Icon.svelte';
  import type { AppStore } from '../lib/store.svelte';
  import { t } from '../i18n';
  let { store, copy }: { store: AppStore; copy: (text: string) => Promise<void> } = $props();
  const mac = $derived(store.boot?.macs[0] ?? '');
  let copied = $state(false);
  async function onCopy() {
    try { await copy(mac); copied = true; } catch { copied = false; }
  }
</script>

<div class="center-page">
  <div class="dialog license">
    <div class="dialog-title">{t('licence.title')}</div>
    <div class="dialog-body inline">
      <input class="input" readonly aria-label={t('licence.machineAddress')} value={mac} />
      <button class="copy-btn" onclick={onCopy}>{#if copied}<Icon name="check" />{t('common.copied')}{:else}<Icon name="copy" />{t('common.copy')}{/if}</button>
    </div>
  </div>
</div>
