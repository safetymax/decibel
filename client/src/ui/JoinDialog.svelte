<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import { parseInvite } from '../lib/net/invite'
  import Icon from '../lib/icons/Icon.svelte'

  let link = $state('')
  let err = $state('')
  function go() {
    try { app.pendingInvite = parseInvite(link); app.joinOpen = false } catch (e: any) { err = e.message }
  }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); (app.joinOpen = false) } }} />

<div class="overlay" role="presentation" onclick={(e) => e.target === e.currentTarget && (app.joinOpen = false)}>
  <div class="modal" role="dialog" aria-label="Join a server">
    <header><h2>Join a server</h2><p class="muted">Paste the invite link the server host gave you. It contains the server's address and its fingerprint, so Decibel can check it is really that server.</p></header>
    <div class="body">
      <label class="field"><span>Invite link</span>
        <input class="input mono" bind:value={link} placeholder="decibel://host:7700/?fp=…&i=…" onkeydown={(e) => e.key === 'Enter' && go()} />
      </label>
      {#if err}<p class="error-text">{err}</p>{/if}
    </div>
    <footer><button class="btn ghost" onclick={() => (app.joinOpen = false)}>Cancel</button><button class="btn primary" onclick={go} disabled={!link.trim()}><Icon name="chevron-right" size={18} /> Continue</button></footer>
  </div>
</div>
