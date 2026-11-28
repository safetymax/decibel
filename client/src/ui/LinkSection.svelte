<script lang="ts">
  // Channel settings > Linked server: share this text channel with a channel on another server.
  // Both sides agree: one makes a link code, the other pastes it. Server-to-server, no service between.
  import type { ServerState } from '../lib/state/server.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { server, channelId }: { server: ServerState; channelId: number } = $props()
  let link = $derived(server.links[channelId])
  let code = $state('')
  let paste = $state('')
  let err = $state('')
  let busy = $state(false)
  let copied = $state(false)

  async function run(f: () => Promise<void>) {
    err = ''; busy = true
    try { await f() } catch (e: any) { err = e?.msg ?? e?.message ?? String(e) }
    busy = false
  }
  const make = () => run(async () => { code = (await server.conn.request<{ code: string }>('link.offer', { channel_id: channelId })).code })
  const accept = () => run(async () => { await server.conn.request('link.accept', { channel_id: channelId, code: paste.trim() }); paste = ''; await server.loadLinks() })
  const unlink = () => { if (confirm(`Unlink from ${link?.peer_name}? New messages stop going between the servers. Messages already there stay.`)) run(async () => { await server.conn.request('link.remove', { channel_id: channelId }); await server.loadLinks() }) }
  const mute = (muted: boolean) => run(async () => { await server.conn.request('link.mute', { channel_id: channelId, muted }); await server.loadLinks() })
  async function copy() { try { await navigator.clipboard.writeText(code); copied = true; setTimeout(() => (copied = false), 1500) } catch { /* select by hand */ } }
</script>

<section class="link" data-testid="link-section">
  <h3><Icon name="link" size={15} /> Linked server</h3>
  {#if link}
    <p>Linked with <b>{link.peer_name}</b> #{link.peer_channel}. Messages here are also stored on that server, and theirs here.</p>
    {#if link.muted}<p class="faint small" data-testid="link-muted">Muted: what {link.peer_name} sends is dropped here. Your messages still go there.</p>{/if}
    <div class="row">
      <button type="button" class="btn small" disabled={busy} onclick={() => mute(!link.muted)} data-testid="link-mute">{link.muted ? 'Unmute this link' : 'Mute this link'}</button>
      <button type="button" class="btn small danger" disabled={busy} onclick={unlink}>Unlink</button>
    </div>
  {:else}
    <p class="faint">Share this channel with a channel on another server, for example a sister community. Both servers keep a copy; each moderates its own.</p>
    <div class="row">
      <button type="button" class="btn small" disabled={busy} onclick={make} data-testid="link-make">Make a link code</button>
      <span class="faint small">for the other server's admin (works once, for 24 hours)</span>
    </div>
    {#if code}<div class="code"><input class="input mono" readonly value={code} aria-label="Link code" onfocus={(e) => (e.target as HTMLInputElement).select()} /><button type="button" class="btn small" onclick={copy}>{copied ? 'Copied' : 'Copy'}</button></div>{/if}
    <div class="code">
      <input class="input mono" bind:value={paste} placeholder="Or paste their code: decibel-link://…" aria-label="Their link code" />
      <button type="button" class="btn small primary" disabled={busy || !paste.trim()} onclick={accept} data-testid="link-accept">Link</button>
    </div>
  {/if}
  {#if err}<p class="error-text">{err}</p>{/if}
</section>

<style>
  .link { margin: 6px 0 12px; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-bg); border: 1px solid var(--db-border); display: grid; gap: 8px; }
  h3 { margin: 0; font-size: 0.875rem; display: flex; gap: 6px; align-items: center; }
  p { margin: 0; font-size: 0.8125rem; }
  .row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .code { display: flex; gap: 6px; }
  .code .input { flex: 1; min-width: 0; font-size: 0.75rem; }
  .small { font-size: 0.75rem; }
</style>
