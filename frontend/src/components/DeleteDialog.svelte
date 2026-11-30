<script lang="ts">
  import Icon from './Icon.svelte';
  import type { AppStore } from '../lib/store.svelte';
  import { t } from '../i18n';
  let { store }: { store: AppStore } = $props();
  let confirmBtn = $state<HTMLButtonElement>();
  $effect(() => { if (store.pendingDelete) confirmBtn?.focus(); });
</script>

{#if store.pendingDelete}
  <div class="modal-back" role="presentation" onkeydown={(e) => e.key === 'Escape' && store.cancelDelete()}>
    <div class="dialog" role="alertdialog" aria-modal="true" aria-labelledby="del-title">
      <div class="dialog-title" id="del-title">{t('main.deleteTitle')}</div>
      <div class="dialog-body">{t('main.deleteBody', { name: store.pendingDelete.name })}</div>
      <div class="dialog-footer">
        <button bind:this={confirmBtn} class="primary" onclick={() => store.confirmDelete()}><Icon name="trash-2" />{t('common.delete')}</button>
        <button onclick={() => store.cancelDelete()}><Icon name="x" />{t('common.cancel')}</button>
      </div>
    </div>
  </div>
{/if}
