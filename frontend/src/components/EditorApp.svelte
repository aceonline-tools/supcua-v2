<script lang="ts">
  import { t } from '../i18n';
  import Icon from './Icon.svelte';
  import EditorScreen from './EditorScreen.svelte';
  import type { AppStore } from '../lib/store.svelte';
  import { errorMessage } from '../i18n';
  let { store }: { store: AppStore } = $props();
</script>

{#if store.editor.script}
  <EditorScreen {store} />
{:else if !store.error}
  <p class="muted editor-loading">{t('editor.loading')}</p>
{/if}
{#if store.error}
  <div class="notices" role="region" aria-label={t('editor.notifications')}>
    <div class="banner" role="alert">{errorMessage(store.error)}<button onclick={() => (store.error = null)}><Icon name="x" />{t('common.dismiss')}</button></div>
  </div>
{/if}
