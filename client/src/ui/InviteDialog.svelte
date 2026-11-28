<script lang="ts">
  import type { ServerState } from '../lib/state/server.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  let { server, onclose }: { server: ServerState; onclose: () => void } = $props()
  let maxUses = $state(1)
  let expires = $state(86400)
  let link = $state('')
  let err = $state('')
  let copied = $state(false)
  async function create() {
    err = ''
    try { link = (await server.conn.request('invite.create', { max_uses: maxUses, expires_in_sec: expires })).link } catch (e: any) { err = e.msg ?? e.code }
  }
  // With a real certificate (Tailscale, Let's Encrypt), the server also has a web page per invite:
  // a normal https link is clickable in any chat or email and explains + downloads Decibel.
  let tls = $state('')
  $effect(() => { fetch(server.baseUrl() + '/api/label').then((r) => r.json()).then((l) => (tls = l.tls ?? '')).catch(() => {}) })
  let web = $derived.by(() => {
    if (!link || tls !== 'ca') return '' // the label says 'ca' for Tailscale and certificate files
    try {
      const u = new URL(link.replace(/^decibel:/i, 'x-decibel:'))
      return `https://${u.host}/join/${u.searchParams.get('i')}#fp=${u.searchParams.get('fp')}`
    } catch { return '' }
  })
  let copiedWhich = $state('')
  function copy(v = link) { navigator.clipboard.writeText(v); copiedWhich = v; copied = true; setTimeout(() => { copied = false; copiedWhich = '' }, 1500) }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); onclose() } }} />

<div class="overlay" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="modal" role="dialog" aria-label="Invite people">
    <header><h2>Invite people</h2><p class="muted">Anyone with the link can join until it runs out. Send it privately.</p></header>
    <div class="body">
      <div class="row">
        <label class="field"><span>Uses</span><select class="input" bind:value={maxUses}><option value={1}>1 person</option><option value={5}>5</option><option value={25}>25</option><option value={0}>No limit</option></select></label>
        <label class="field"><span>Expires</span><select class="input" bind:value={expires}><option value={3600}>1 hour</option><option value={86400}>1 day</option><option value={604800}>1 week</option><option value={0}>Never</option></select></label>
      </div>
      {#if web}
        <div class="lbl">Link to send <small class="faint">clickable in any chat or email; opens a page that explains Decibel and helps install it</small></div>
        <div class="link"><code class="mono">{web}</code><button class="btn small" onclick={() => copy(web)}><Icon name={copiedWhich === web ? 'check' : 'copy'} size={14} /> {copiedWhich === web ? 'Copied' : 'Copy'}</button></div>
      {/if}
      {#if link}
        {#if web}<div class="lbl">App link <small class="faint">for people who already have Decibel (paste it in Join a server)</small></div>{/if}
        <div class="link"><code class="mono">{link}</code><button class="btn small" onclick={() => copy(link)}><Icon name={copiedWhich === link ? 'check' : 'copy'} size={14} /> {copiedWhich === link ? 'Copied' : 'Copy'}</button></div>
      {/if}
      {#if err}<p class="error-text">{err}</p>{/if}
    </div>
    <footer><button class="btn ghost" onclick={onclose}>Close</button><button class="btn primary" onclick={create}><Icon name="link" size={16} /> Create link</button></footer>
  </div>
</div>

<style>
  .lbl { font-size: 0.8125rem; font-weight: 600; margin: 4px 0 -2px; display: flex; flex-direction: column; }
  .lbl small { font-weight: 400; }
  .row { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .link { display: flex; gap: 8px; align-items: center; background: var(--db-bg); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 8px; }
  .link code { flex: 1; font-size: 0.7812rem; overflow-wrap: anywhere; }
</style>
