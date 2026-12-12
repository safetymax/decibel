<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import { parseInvite } from '../lib/net/invite'
  import { openExternal } from '../lib/net/external'
  import Icon from '../lib/icons/Icon.svelte'

  const HOST_URL = 'https://decibelchat.de/host/'
  let link = $state('')
  let err = $state('')
  let input = $state<HTMLInputElement>()
  $effect(() => { input?.focus() })
  function go() {
    if (!link.trim()) return
    try { app.pendingInvite = parseInvite(link.trim()); app.joinOpen = false } catch (e: any) { err = e.message }
  }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); (app.joinOpen = false) } }} />

<div class="overlay" role="presentation" onclick={(e) => e.target === e.currentTarget && (app.joinOpen = false)}>
  <div class="modal" role="dialog" aria-modal="true" aria-labelledby="join-h">
    <header>
      <h2 id="join-h">Join with an invite</h2>
      <p class="muted">Paste the invite link the person who runs the server gave you. It holds the server’s address and its key, so Decibel can check it is really that server.</p>
    </header>
    <div class="body">
      <label class="field"><span>Invite link</span>
        <input bind:this={input} class="input mono" bind:value={link} placeholder="decibel://host:7700/?fp=…&i=…" aria-invalid={!!err} aria-describedby="join-note" oninput={() => (err = '')} onkeydown={(e) => e.key === 'Enter' && go()} />
      </label>
      {#if err}<p class="error-text" role="alert">{err}</p>{/if}
      <p id="join-note" class="faint small">Decibel reads the link on this device and contacts only that server. Next you see its key, what the host can read and its rules before anything is joined.</p>
      <p class="faint small">No invite yet? Ask a friend who runs a server, or <a href={HOST_URL} target="_blank" rel="noopener noreferrer" onclick={(e) => { if (openExternal(HOST_URL)) e.preventDefault() }}>run a server</a> yourself.</p>
    </div>
    <footer><button class="btn ghost" onclick={() => (app.joinOpen = false)}>Cancel</button><button class="btn primary" onclick={go} disabled={!link.trim()}><Icon name="chevron-right" size={18} /> Continue</button></footer>
  </div>
</div>

<style>
  header h2 { font: 650 1.5rem/1.2 var(--db-font-display); letter-spacing: -0.02em; }
  .small { font-size: 0.8125rem; margin: 0 0 8px; line-height: 1.45; }
  a { color: var(--db-accent); }
</style>
