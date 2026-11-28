<script lang="ts">
  // A channel of a kind this version doesn't know (the server is newer): say so instead of hiding it.
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  let { kind }: { kind: string } = $props()
  let busy = $state(false)
  let msg = $state('')
</script>

<div class="wrap">
  <Icon name="help" size={36} />
  <h2>This channel needs a newer Decibel</h2>
  <p class="muted">The server has a kind of channel ("{kind}") that Decibel {__APP_VERSION__} can't show yet. Updating brings it in; everything else keeps working.</p>
  <button class="btn primary" disabled={busy} onclick={async () => { busy = true; msg = await app.checkUpdate(); busy = false }}>{busy ? 'Checking…' : 'Check for updates'}</button>
  {#if msg}<p class="faint small">{msg}</p>{/if}
</div>

<style>
  .wrap { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; padding: 32px; text-align: center; color: var(--db-text-3); }
  h2 { margin: 0; color: var(--db-text); font: 600 1.25rem var(--db-font-display); }
  p { margin: 0; max-width: 440px; }
  .small { font-size: 0.8125rem; }
</style>
