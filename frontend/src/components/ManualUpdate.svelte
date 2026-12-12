<script lang="ts">
  let { version, fallbackVersion = '', showCheckout = false }: { version: string; fallbackVersion?: string; showCheckout?: boolean } = $props();
</script>

{#await import('./ManualUpdateHelp.svelte')}
  <p role="status">Loading update help…</p>
{:then { default: Help }}
  <Help {version} {fallbackVersion} {showCheckout} />
{:catch}
  <p role="alert">Could not load update help. Check your connection and try again.</p>
{/await}
