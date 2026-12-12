<script lang="ts">
  import Button from '$components/ui/Button.svelte';
  import { copyText } from '$lib/clipboard';
  import { relayStore } from '$lib/store';
  import { CHECKOUT_UPDATE_COMMAND, MANAGED_UPDATE_COMMAND, standaloneUpdateCommand } from '$lib/manual-update';
  import { SETUP_MENU_COMMAND } from '$lib/updates';

  let { version, fallbackVersion = '', showCheckout = false }: { version: string; fallbackVersion?: string; showCheckout?: boolean } = $props();
  const standalone = $derived(standaloneUpdateCommand(version) || standaloneUpdateCommand(fallbackVersion));

  async function copyCommand(command: string) {
    if (await copyText(command)) {
      relayStore.showToast('Update command copied.');
    } else {
      relayStore.showToast('Could not copy. Select it manually.', true);
    }
  }
</script>

<p>Herdr TUI relay</p>
<pre class="update-command"><code>{MANAGED_UPDATE_COMMAND}</code></pre>
<Button size="sm" onclick={() => copyCommand(MANAGED_UPDATE_COMMAND)}>Copy Herdr TUI Command</Button>
<p>herdr-app and Rex relays</p>
{#if standalone}
  <pre class="update-command"><code>{standalone}</code></pre>
  <Button size="sm" onclick={() => copyCommand(standalone)}>Copy Standalone Command</Button>
{:else}
  <p>Use the latest release from the <a href="https://github.com/0cv/herdr-mobile-relay/releases">releases page</a>.</p>
{/if}
<p class="hint">Restart installed services after a standalone install. For foreground Quick Start, update manually and restart Quick Start for every release.</p>
<p class="hint">Phone updates need a background service. Open the setup menu:</p>
<pre class="update-command"><code>{SETUP_MENU_COMMAND}</code></pre>
<p class="hint">Select the relay and install Tailscale → Always on Tailscale or the stable Cloudflare setup.</p>
{#if showCheckout}
  <details class="checkout-update">
    <summary>Prefer to keep using a source checkout?</summary>
    <p class="hint">Run this from the checkout directory:</p>
    <pre class="update-command"><code>{CHECKOUT_UPDATE_COMMAND}</code></pre>
    <Button variant="secondary" size="sm" onclick={() => copyCommand(CHECKOUT_UPDATE_COMMAND)}>Copy Checkout Command</Button>
  </details>
{/if}
