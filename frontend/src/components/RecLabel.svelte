<script lang="ts">
  let { idle, alt, active }: { idle: string; alt: string; active: boolean } = $props();
</script>

<span class="rec-lbl"><span class:off={active}>{idle}</span><span class:off={!active} aria-hidden={!active}>{alt}</span></span>
