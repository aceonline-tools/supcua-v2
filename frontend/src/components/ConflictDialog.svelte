<script lang="ts">
  import { t } from '../i18n';
  import Icon from './Icon.svelte';
  import { FIELD_LABEL, type EditorStore } from '../lib/editor.svelte';
  import { formatHotkey } from '../lib/format';
  let { ed }: { ed: EditorStore } = $props();
  let yes = $state<HTMLButtonElement>();
  $effect(() => { if (ed.conflicts) yes?.focus(); });
</script>

{#if ed.conflicts}
  <div class="modal-back" role="presentation">
    <div class="dialog" role="alertdialog" aria-modal="true" aria-labelledby="hc-title">
      <div class="dialog-title" id="hc-title">{t('editor.hotkeyConflict')}</div>
      <div class="dialog-body">
        {#each ed.conflicts as c (c.scriptId + c.field)}
          <p>{t('editor.conflictBody', { hotkey: formatHotkey(c.hotkey), field: t(FIELD_LABEL[c.field]), name: c.name })}</p>
          <p class="muted">{t('editor.conflictOverride', { name: c.name })}</p>
        {/each}
      </div>
      <div class="dialog-footer">
        <button bind:this={yes} class="primary" onclick={() => ed.resolveConflict(true)}><Icon name="check" />{t('common.yes')}</button>
        <button onclick={() => ed.resolveConflict(false)}><Icon name="x" />{t('common.no')}</button>
      </div>
    </div>
  </div>
{/if}
