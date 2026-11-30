<script lang="ts">
  import Icon from './Icon.svelte';
  import type { AppStore } from '../lib/store.svelte';
  import { errorMessage, t } from '../i18n';
  let { store }: { store: AppStore } = $props();
  const u = $derived(store.update);
</script>

{#if u}
  <div class="modal-back" role="presentation">
    <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="up-title">
      <div class="dialog-title" id="up-title">{t('update.title')}</div>
      <div class="dialog-body">
        {t('update.newVersion', { tag: u.tag })}
        {#if u.applying}
          <div class="progress" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={u.pct}><span style:width={u.pct + '%'}></span></div>
        {/if}
        {#if u.failed}<div class="err" role="alert">{errorMessage(u.failed)}</div>{/if}
      </div>
      <div class="dialog-footer">
        <button class="primary" disabled={u.applying} onclick={() => store.applyUpdate()}><Icon name="download" />{t('common.update')}</button>
        <button disabled={u.applying} onclick={() => store.skipUpdate()}><Icon name="skip-forward" />{t('common.skip')}</button>
      </div>
    </div>
  </div>
{/if}
