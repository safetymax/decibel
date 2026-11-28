<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { formatFingerprint } from '../lib/crypto/ident'
  import { parseInvite } from '../lib/net/invite'
  import Icon from '../lib/icons/Icon.svelte'

  let { server }: { server: ServerState } = $props()
  let fresh = $state('')
  let err = $state('')
  let showFresh = $state(false)

  async function acceptFresh() {
    err = ''
    try {
      const inv = parseInvite(fresh)
      if (inv.fp !== server.mismatch?.got) { err = 'That invite has a different fingerprint than the server is showing now. Do not continue.'; return }
      await server.conn.acceptNewFingerprint(inv.fp)
      await app.vault.addServer(server.accountId, { hostPort: server.hostPort, fp: inv.fp, mode: app.vault.accounts().find((a) => a.id === server.accountId)?.servers.find((s) => s.hostPort === server.hostPort)?.mode ?? 'main', name: server.server.name })
      server.fp = inv.fp
    } catch (e: any) { err = e.message }
  }
</script>

<div class="full" role="alertdialog" aria-label="Server identity changed">
  <div class="box">
    <div class="icon"><Icon name="shield-alert" size={40} /></div>
    <h1>This server's identity changed</h1>
    <p><b>{server.server.name || server.hostPort}</b> is answering with a different key than the one Decibel remembered. Someone may be pretending to be this server, or the host reinstalled it.</p>
    <p class="muted">Decibel did not send anything to it. Don't continue unless the host tells you they changed the server's key.</p>
    <div class="cmp">
      <div><div class="faint small">Remembered</div><div class="fp-grid">{#each formatFingerprint(server.mismatch?.pinned ?? '').split('-') as g}<span>{g}</span>{/each}</div></div>
      <div><div class="faint small">Now showing</div><div class="fp-grid bad">{#each formatFingerprint(server.mismatch?.got ?? '').split('-') as g}<span>{g}</span>{/each}</div></div>
    </div>
    {#if showFresh}
      <label class="field"><span>Paste a fresh invite from the host</span><input class="input mono" bind:value={fresh} /></label>
      {#if err}<p class="error-text">{err}</p>{/if}
      <div class="row"><button class="btn ghost" onclick={() => (showFresh = false)}>Back</button><button class="btn" onclick={acceptFresh} disabled={!fresh}>Trust the new key</button></div>
    {:else}
      <div class="row">
        <button class="btn primary" onclick={() => app.leave(server)}><Icon name="door" size={18} /> Leave this server</button>
        <button class="btn ghost" onclick={() => (showFresh = true)}>I have a fresh invite from the host</button>
      </div>
    {/if}
  </div>
</div>

<style>
  .full { position: fixed; inset: 0; z-index: 100; background: #140b0d; display: grid; place-items: center; padding: 16px; overflow-y: auto; }
  .box { width: min(620px, 100%); }
  .icon { color: var(--db-danger); margin-bottom: 12px; }
  h1 { margin: 0 0 12px; color: var(--db-danger); }
  p { margin: 0 0 12px; }
  .small { font-size: 0.75rem; margin-bottom: 6px; }
  .cmp { display: grid; gap: 14px; margin: 20px 0 24px; }
  .fp-grid.bad span { border-color: var(--db-danger); color: var(--db-danger); }
  .row { display: flex; gap: 10px; flex-wrap: wrap; }
</style>
