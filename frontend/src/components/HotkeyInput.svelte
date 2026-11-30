<script lang="ts">
  import Icon from './Icon.svelte';
  import type { Hotkey } from '../api/types';
  import { formatHotkey } from '../lib/format';
  import { t } from '../i18n';
  let { label, hotkey, capturing, onstart, oncancel, onclear }: {
    label: string; hotkey: Hotkey | null | undefined; capturing: boolean;
    onstart: () => void; oncancel: () => void; onclear: () => void;
  } = $props();
</script>

<div class="hk">
  <button type="button" class="input hk-field" class:capturing aria-label={label}
    onclick={() => (capturing ? oncancel() : onstart())} onblur={() => capturing && oncancel()}><Icon name="keyboard" />
    {#if capturing}<span class="accent">{t('common.pressKeys')}</span>
    {:else if hotkey}<kbd title={formatHotkey(hotkey)}>{formatHotkey(hotkey)}</kbd>
    {:else}<span class="muted">{t('common.none')}</span>{/if}

  </button>
  {#if hotkey && !capturing}<button type="button" class="link" aria-label={t('common.clearLabel', { label })} onclick={onclear}><Icon name="x" size={12} />{t('common.clear')}</button>{/if}
</div>
