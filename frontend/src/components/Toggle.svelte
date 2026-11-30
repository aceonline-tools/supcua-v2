<script lang="ts">
  import Icon from './Icon.svelte';
  let { checked, label, onchange, disabled = false, id, labelledby }: { checked: boolean; label: string; onchange: (v: boolean) => void; disabled?: boolean; id?: string; labelledby?: string } = $props();
</script>

<button {id} class="switch" role="switch" aria-checked={checked} aria-label={labelledby ? undefined : label} aria-labelledby={labelledby} title={label} {disabled} onclick={() => onchange(!checked)}><Icon name={checked ? 'check' : 'x'} size={10} /></button>
