<script lang="ts">
  import QrCode from './QrCode.svelte'
  import { app } from '../lib/state/app.svelte'
  import type { Friend } from '../lib/dm/dm.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import FriendAvatar from './FriendAvatar.svelte'

  let tab = $state<'all' | 'requests'>('all')
  let qr = $state(false)
  let dm = $derived(app.dm)
  let list = $derived(Object.values(dm?.friends ?? {}))
  let friends = $derived(list.filter((f) => f.state === 'friend').sort((a, b) => a.name.localeCompare(b.name)))
  let incoming = $derived(list.filter((f) => f.state === 'incoming'))
  let outgoing = $derived(list.filter((f) => f.state === 'outgoing'))
  let err = $state('')
  const routeNames = (hosts: string[]) => hosts.map((h) => app.servers.find((s) => s.hostPort === h)?.server.name || h).join(', ')

  let linkIn = $state(app.pendingFriendLink ?? '')
  let myLink = $state('')
  let linkMsg = $state('')
  let copied = $state(false)
  $effect(() => { if (app.pendingFriendLink) { linkIn = app.pendingFriendLink; app.pendingFriendLink = null } })
  const myName = () => app.servers.find((s) => s.token === dm?.token)?.profiles[dm?.token ?? '']?.name ?? app.activeAccount?.label ?? ''
  async function makeLink() { await run(async () => { myLink = await dm!.createFriendLink(myName()); copied = false }) }
  async function useLink() {
    linkMsg = ''
    await run(async () => { const n = await dm!.useFriendLink(linkIn, myName()); linkMsg = `Friend request sent to ${n}.`; linkIn = '' })
  }
  async function copy() { await navigator.clipboard.writeText(myLink); copied = true }
  async function run(fn: () => Promise<unknown>) { err = ''; try { await fn() } catch (e: any) { err = e?.message ?? String(e) } }
  function open(f: Friend) { app.homeView = { kind: 'dm', friend: f.account } }
  // Online if they're online on a server you share (main identity).
  const online = (f: Friend) => app.servers.some((s) => s.online.includes(f.account))
</script>

<header class="top">
  <Icon name="users" size={20} /><h1>Friends</h1>
  <div class="tabs" role="tablist">
    <button role="tab" aria-selected={tab === 'all'} class:on={tab === 'all'} onclick={() => (tab = 'all')}>All</button>
    <button role="tab" aria-selected={tab === 'requests'} class:on={tab === 'requests'} onclick={() => (tab = 'requests')}>Requests {#if incoming.length}<span class="badge">{incoming.length}</span>{/if}</button>
  </div>
</header>

<div class="body">
  {#if !dm?.ready}
    <p class="muted">{dm?.error || 'Starting direct messages…'}</p>
  {:else}
    {#if err}<p class="error-text">{err}</p>{/if}
    {#if tab === 'all'}
      {#if friends.length === 0}
        <div class="empty">
          <h2>No friends yet</h2>
          <p class="muted">Open someone's profile on a server you share (click their name) and press <b>Add friend</b>. Once they accept, you can message each other even when you share no server anymore.</p>
        </div>
      {:else}
        <ul class="rows">
          {#each friends as f (f.account)}
            <li>
              <button class="row" onclick={() => open(f)}>
                <span class="av"><FriendAvatar account={f.account} name={f.name} size={34} /><i class:on={online(f)}></i></span>
                <span class="lbl"><b>{f.name}</b><small class="faint">{online(f) ? 'Online' : 'Not on a shared server right now'}</small></span>
              </button>
              <button class="icon-btn" title="Message" onclick={() => open(f)}><Icon name="send" size={16} /></button>
              <button class="icon-btn" title="Remove friend" onclick={() => confirm(`Remove ${f.name}? They can't message you anymore until you're friends again.`) && run(() => dm!.forget(f.account))}><Icon name="x" size={16} /></button>
            </li>
          {/each}
        </ul>
      {/if}
    {:else}
      <h3>Incoming</h3>
      {#if incoming.length === 0}<p class="faint small">No requests waiting.</p>{/if}
      <ul class="rows">
        {#each incoming as f (f.account)}
          <li>
            <span class="row static"><span class="av"><FriendAvatar account={f.account} name={f.name} size={34} /></span><span class="lbl"><b>{f.name}</b><small class="faint">via {f.via ?? 'a shared server'} · {new Date(f.since).toLocaleString()}</small></span></span>
            <button class="btn small primary" onclick={() => run(() => dm!.accept(f.account))}>Accept</button>
            <button class="btn small" onclick={() => run(() => dm!.forget(f.account, false))}>Decline</button>
          </li>
        {/each}
      </ul>
      <h3>Sent</h3>
      {#if outgoing.length === 0}<p class="faint small">No requests sent.</p>{/if}
      <ul class="rows">
        {#each outgoing as f (f.account)}
          <li>
            <span class="row static"><span class="av"><FriendAvatar account={f.account} name={f.name} size={34} /></span><span class="lbl"><b>{f.name}</b><small class="faint">Waiting for them to accept</small></span></span>
            <button class="btn small" onclick={() => run(() => dm!.forget(f.account, false))}>Cancel</button>
          </li>
        {/each}
      </ul>
    {/if}

    <section class="add">
      <h3>Add a friend without a shared server</h3>
      <div class="addrow">
        <input class="input" placeholder="Paste a friend link (decibel://friend#…)" bind:value={linkIn} onkeydown={(e) => e.key === 'Enter' && useLink()} />
        <button class="btn primary" disabled={!linkIn.trim()} onclick={useLink}>Send request</button>
      </div>
      {#if linkMsg}<p class="small ok">{linkMsg}</p>{/if}
      <div class="addrow">
        {#if myLink}
          <input class="input mono" readonly value={myLink} onfocus={(e) => (e.target as HTMLInputElement).select()} />
          <button class="btn" onclick={copy}><Icon name={copied ? 'check' : 'copy'} size={14} /> {copied ? 'Copied' : 'Copy'}</button>
          <button class="btn" onclick={() => (qr = !qr)}><Icon name="qr" size={14} /> {qr ? 'Hide QR' : 'QR code'}</button>
        {:else}
          <button class="btn" onclick={makeLink}><Icon name="link" size={14} /> Make my friend link</button>
        {/if}
      </div>
      {#if myLink && qr}<div class="qrbox"><QrCode text={myLink} size={240} /><p class="faint small">Scan with the other person's phone camera and send them the link, or show it on a call.</p></div>{/if}
      <p class="faint small">Your link works for 7 days and up to 5 requests. Send it privately: whoever has it can ask to be your friend (you still decide).</p>
    </section>

    <section class="privacy">
      <h3>Privacy</h3>
      <label class="check"><input type="checkbox" checked={dm.allowRequests} onchange={(e) => run(() => dm!.setAllowRequests((e.target as HTMLInputElement).checked))} />
        <span><b>People on servers I share can send me friend requests</b><br /><small class="faint">Turned off, nobody can send you new requests. Existing friends are not affected.</small></span></label>
      <p class="small muted"><Icon name="lock" size={14} /> Direct messages are end-to-end encrypted. They travel through encrypted mailboxes that your servers keep for you:
        <b>{dm.routes.length ? routeNames(dm.routes.map((r) => r.host)) : 'none yet'}</b>. Those hosts can't read them or see who sent them.</p>
      {#if !dm.routes.length}<p class="small warn">None of your servers keeps DM mailboxes, so nobody can reach you by DM yet. Ask a host to turn on <code>[dm] mailboxes</code>.</p>{/if}
      <h3>Where friends can reach you</h3>
      <ul class="reach">
        {#each dm.reachability() as r (r.host)}
          <li><Icon name={r.state === 'inbox' ? 'check' : r.state === 'persona' ? 'user' : r.state === 'setup' || r.state === 'offline' ? 'clock' : 'x'} size={14} />
            <span><b>{r.name}</b> <span class="faint">{r.why}</span></span></li>
        {/each}
      </ul>
      {#if dm.reachability().some((r) => r.err)}<button class="btn small" onclick={() => dm!.retrySetup()}><Icon name="swap" size={14} /> Try again</button>{/if}
    </section>
  {/if}
</div>

<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0 8px 0 0; }
  .tabs { display: flex; gap: 2px; }
  .tabs button { border: 0; background: none; padding: 5px 12px; border-radius: var(--db-radius-sm); color: var(--db-text-2); display: inline-flex; align-items: center; gap: 6px; }
  .tabs button.on { background: var(--db-surface-3); color: var(--db-text); }
  .badge { min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px; background: var(--db-highlight); color: var(--db-mention); font-size: 0.6875rem; font-weight: 700; display: inline-grid; place-items: center; }
  .body { flex: 1; overflow-y: auto; padding: 18px 24px 40px; max-width: 760px; }
  .empty h2 { margin: 6px 0; font: 600 1.25rem var(--db-font-display); }
  h3 { margin: 20px 0 8px; font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--db-text-3); }
  .rows { list-style: none; margin: 0; padding: 0; display: grid; gap: 2px; }
  .rows li { display: flex; align-items: center; gap: 6px; border-top: 1px solid var(--db-border); padding: 4px 0; }
  .row { flex: 1; min-width: 0; display: flex; align-items: center; gap: 10px; border: 0; background: none; padding: 6px 8px; border-radius: var(--db-radius); text-align: left; color: var(--db-text); }
  button.row:hover { background: var(--db-hover); }
  .av { position: relative; display: inline-flex; flex: none; }
  .av i { position: absolute; right: -2px; bottom: -2px; width: 12px; height: 12px; border-radius: 50%; background: var(--db-text-3); border: 3px solid var(--db-bg); }
  .av i.on { background: var(--db-ok); }
  .lbl { display: flex; flex-direction: column; min-width: 0; line-height: 1.25; }
  .lbl small { font-size: 0.75rem; }
  .privacy { margin-top: 28px; }
  .qrbox { display: flex; gap: 14px; align-items: center; margin: 8px 0; }
  .reach { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; font-size: 0.8125rem; }
  .reach li { display: flex; gap: 8px; align-items: baseline; }
  .add { margin-top: 24px; }
  .addrow { display: flex; gap: 8px; margin: 6px 0; }
  .addrow .input { flex: 1; min-width: 0; }
  .ok { color: var(--db-ok); }
  .small { font-size: 0.8125rem; }
  .warn { color: var(--db-warn); }
</style>
