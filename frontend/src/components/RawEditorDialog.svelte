<script lang="ts">
  import { t } from '../i18n';
  import Icon from './Icon.svelte';
  import type { EditorStore } from '../lib/editor.svelte';
  let { ed }: { ed: EditorStore } = $props();
</script>

{#if ed.raw}
  <div class="modal-back" role="presentation">
    <div class="dialog wide" role="dialog" aria-modal="true" aria-labelledby="raw-title">
      <div class="dialog-title" id="raw-title">{t('editor.rawJSON')}</div>
      <div class="dialog-body">
        <textarea data-testid="editor-script-json" class="input full raw" spellcheck="false" aria-label={t('editor.scriptJSON')} bind:value={ed.raw.text} oninput={() => ed.raw && (ed.raw.error = '')}></textarea>
        <div class="msg-slot">{#if ed.raw.error}<div class="err" role="alert">{t(ed.raw.error)}</div>{/if}</div>
      </div>
      <div class="dialog-footer">
        <button class="primary" onclick={() => ed.raw && ed.applyRaw(ed.raw.text)}><Icon name="check" />{t('common.apply')}</button>
        <button onclick={() => ed.closeRaw()}><Icon name="x" />{t('common.cancel')}</button>
      </div>
    </div>
  </div>
{/if}
