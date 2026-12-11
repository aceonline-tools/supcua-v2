<script lang="ts">
  import { t } from '../i18n';
  import Icon from './Icon.svelte';
  import { FIELD_LABEL, type EditorStore } from '../lib/editor.svelte';
  import type { MsgId } from '../i18n';
  import { formatHotkey } from '../lib/format';
  import { overlapOf } from '../lib/chord';
  let { ed }: { ed: EditorStore } = $props();
  let yes = $state<HTMLButtonElement>();
  // Self/app conflicts cannot be overridden: the dialog only informs, and the hotkey must change.
  const blocked = $derived(!!ed.conflicts?.some((c) => c.kind === 'self' || c.kind === 'app'));
  const APP_FIELD = { global_hotkey: 'settings.globalHotkey', overlay_hotkey: 'settings.overlayHotkey', capture_hotkey: 'settings.captureHotkey' } as const;
  const fieldLabel = (f: string) => t((FIELD_LABEL as Record<string, MsgId>)[f] ?? (APP_FIELD as Record<string, MsgId>)[f] ?? 'editor.saveHotkey');
  $effect(() => { if (ed.conflicts) yes?.focus(); });
</script>

{#if ed.conflicts}
  <div class="modal-back" role="presentation">
    <div class="dialog" role="alertdialog" aria-modal="true" aria-labelledby="hc-title">
      <div class="dialog-title" id="hc-title">{t('editor.hotkeyConflict')}</div>
      <div class="dialog-body">
        {#each ed.conflicts as c, i (i)}
          {@const over = overlapOf(ed.script, c)}
          {#if over && c.kind === 'self'}
            <p data-conflict="self-overlap">{t('editor.conflictOverlapSelf', { mine: formatHotkey(over.mine), hotkey: formatHotkey(over.theirs), field: fieldLabel(over.field) })}</p>
          {:else if over && c.kind === 'app'}
            <p data-conflict="app-overlap">{t('editor.conflictOverlapApp', { mine: formatHotkey(over.mine), hotkey: formatHotkey(over.theirs), field: fieldLabel(c.field) })}</p>
          {:else if over}
            <p data-conflict="script-overlap">{t('editor.conflictOverlap', { mine: formatHotkey(over.mine), hotkey: formatHotkey(over.theirs), field: fieldLabel(c.field), name: c.name ?? '' })}</p>
            {#if !blocked}<p class="muted">{t('editor.conflictOverride', { name: c.name ?? '' })}</p>{/if}
          {:else if c.kind === 'self'}
            <p data-conflict="self">{t('editor.conflictSelf', { hotkey: formatHotkey(c.hotkey), field: fieldLabel(c.field) })}</p>
          {:else if c.kind === 'app'}
            <p data-conflict="app">{t('editor.conflictApp', { hotkey: formatHotkey(c.hotkey), field: fieldLabel(c.field) })}</p>
          {:else}
            <p data-conflict="script">{t('editor.conflictBody', { hotkey: formatHotkey(c.hotkey), field: fieldLabel(c.field), name: c.name ?? '' })}</p>
            {#if !blocked}<p class="muted">{t('editor.conflictOverride', { name: c.name ?? '' })}</p>{/if}
          {/if}
        {/each}
      </div>
      <div class="dialog-footer">
        {#if blocked}
          <button bind:this={yes} class="primary" onclick={() => ed.resolveConflict(false)}><Icon name="check" />{t('common.ok')}</button>
        {:else}
          <button bind:this={yes} class="primary" onclick={() => ed.resolveConflict(true)}><Icon name="check" />{t('common.yes')}</button>
          <button onclick={() => ed.resolveConflict(false)}><Icon name="x" />{t('common.no')}</button>
        {/if}
      </div>
    </div>
  </div>
{/if}
