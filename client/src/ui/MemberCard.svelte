<script lang="ts">
  import { imitatedFriend, sameLooking } from '../lib/lookalike'
  import type { ServerState } from '../lib/state/server.svelte'
  import { P } from '../lib/perm'
  import ProfileCard from './ProfileCard.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import { app } from '../lib/state/app.svelte'

  let { server, token, x, y, onclose }: { server: ServerState; token: string; x: number; y: number; onclose: () => void } = $props()
  let m = $derived(server.members[token])
  let err = $state('')
  let done = $state('')
  let mine = $derived(token === server.token)
  // Stay inside the window (UX review B2): open to the left of a click on the right half, and keep the
  // whole card (its real height) on screen.
  let cardH = $state(420)
  let left = $derived(Math.max(8, x > innerWidth / 2 ? x - 332 : Math.min(x + 12, innerWidth - 332)))
  let top = $derived(Math.max(8, Math.min(y - 80, innerHeight - cardH - 8)))
  let assignable = $derived(server.roles.filter((r) => r.id !== 0))

  async function act(t: string, d: any, label: string) {
    err = ''; done = ''
    try { await server.conn.request(t, { token, ...d }); done = label } catch (e: any) { err = e.msg ?? e.code }
  }
  let game = $derived(server.activities[token])
  const since = (t: number) => { const m = Math.max(1, Math.round((Date.now() - t) / 60_000)); return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${m % 60} min` }
  let fr = $derived(app.dm?.friends[token])
  // Pretending to be someone: a look-alike of a friend, or several members with names that look the same.
  let imitates = $derived(!mine && app.dm?.friends ? imitatedFriend(token, server.displayName(token), Object.values(app.dm.friends)) : null)
  let lookCount = $derived(m ? sameLooking(server.displayName(token), Object.keys(server.members).map((t) => server.displayName(t))) : 0)
  let fmsg = $state('')
  async function addFriend() {
    fmsg = ''
    try { await app.dm!.sendRequest(server, token); fmsg = 'Friend request sent.' } catch (e: any) { fmsg = e?.msg ?? e?.message ?? 'Could not send the request.' }
  }
  function openDm() { app.view = 'home'; app.homeView = { kind: 'dm', friend: token }; onclose() }
  function kick() { if (confirm(`Kick ${server.displayName(token)}? They can come back with an invite.`)) act('mod.kick', { reason: prompt('Reason (optional)') ?? '' }, 'Kicked') }
  // Co-owners (owners only): a server shouldn't depend on one person.
  let isOwner = $derived(!!server.members[token]?.owner)
  function coOwner() {
    const n = server.displayName(token)
    const q = isOwner ? `Take back ownership from ${n}? They stay a member with their roles.` : `Make ${n} a co-owner? Co-owners can do everything you can: settings, roles, bans, the admin panel, even taking ownership back from you.`
    if (confirm(q)) act('owner.set', { owner: !isOwner }, isOwner ? 'No longer an owner' : 'Now a co-owner')
  }
  // Ban: a small form in the card (reason + whether servers that follow our ban list see it).
  let banning = $state(false)
  let banReason = $state('')
  let banShare = $state(false)
  function ban() { act('mod.ban', { reason: banReason.trim(), share: banShare }, banShare ? 'Banned and shared' : 'Banned'); banning = false }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); onclose() } }} />

<div class="card menu-pop" style:left="{left}px" style:top="{top}px" role="dialog" aria-label="Profile" bind:clientHeight={cardH}>
  <ProfileCard {server} {token}>
  {#if game}
    <div class="sec play">
      <div class="lbl"><Icon name="gamepad" size={14} /> Playing <b>{game.name}</b></div>
      {#if game.details}<div>{game.details}</div>{/if}
      {#if game.state || game.party}<div class="faint">{game.state ?? ''}{#if game.party}{game.state ? ' · ' : ''}{game.party[0]} of {game.party[1]}{/if}</div>{/if}
      {#if game.started_at}<div class="faint">for {since(game.started_at)}</div>{/if}
    </div>
  {/if}
  {#if imitates}
    <div class="sec look warn" data-testid="imitates"><Icon name="shield-alert" size={16} /><span><b>Not your friend {imitates}.</b> This is another account with a name that looks the same.</span></div>
  {:else if lookCount > 1}
    <div class="sec look" data-testid="same-name"><Icon name="users" size={16} /><span>{lookCount} people here have this name or one that looks like it. The account code below tells them apart.</span></div>
  {/if}
  {#if m}
    <div class="sec">
      {#if m.roles.length}
        <div class="roles">{#each server.roles.filter((r) => m.roles.includes(r.id)) as r (r.id)}<span class="tag"><i style:background={r.color || 'var(--db-text-3)'}></i>{r.name}</span>{/each}</div>
      {/if}
      <div class="faint small">Member since {new Date(m.joined_at).toLocaleDateString()}</div>
      {#if !mine && app.dm?.ready && server.dmMailboxes}
        <div class="frow">
          {#if fr?.state === 'friend'}<button class="btn small primary" onclick={openDm}><Icon name="send" size={14} /> Message</button><span class="faint small">Friends</span>
          {:else if fr?.state === 'outgoing'}<span class="faint small">Friend request sent</span>
          {:else if fr?.state === 'incoming'}<button class="btn small primary" onclick={() => app.dm!.accept(token)}>Accept friend request</button>
          {:else}<button class="btn small" onclick={addFriend}><Icon name="user" size={14} /> Add friend</button>{/if}
        </div>
        {#if fmsg}<div class="small faint">{fmsg}</div>{/if}
      {/if}
      <button class="tok mono faint" title="Copy identity token" onclick={() => navigator.clipboard.writeText(token)}>{token.slice(0, 20)}… <Icon name="copy" size={12} /></button>
    </div>
    {#if server.can(P.MANAGE_ROLES) || (!mine && server.canModerate)}
      <div class="sec mod">
        {#if server.can(P.MANAGE_ROLES) && assignable.length}
          <details><summary>Roles</summary>
            {#each assignable as r (r.id)}
              <label class="check"><input type="checkbox" checked={m.roles.includes(r.id)} onchange={(e) => act('role.assign', { role_id: r.id, on: (e.target as HTMLInputElement).checked }, 'Roles updated')} /> {r.name}</label>
            {/each}
          </details>
        {/if}
        {#if !mine}<div class="row">
          {#if server.can(P.TIMEOUT)}
            <select class="input small" onchange={(e) => { const v = Number((e.target as HTMLSelectElement).value); if (v >= 0) act('mod.timeout', { seconds: v }, v ? 'Timed out' : 'Timeout removed'); (e.target as HTMLSelectElement).value = '-1' }}>
              <option value="-1">Time out…</option><option value="600">10 minutes</option><option value="3600">1 hour</option><option value="86400">1 day</option><option value="604800">1 week</option><option value="0">Remove timeout</option>
            </select>
          {/if}
          {#if server.you.owner && server.members[token]}<button class="btn small" onclick={coOwner} data-testid="co-owner">{isOwner ? 'Remove as owner' : 'Make co-owner'}</button>{/if}
          {#if server.can(P.KICK)}<button class="btn small" onclick={kick}>Kick</button>{/if}
          {#if server.can(P.BAN)}<button class="btn small danger" aria-expanded={banning} onclick={() => (banning = !banning)}>Ban</button>{/if}
        </div>{/if}
        {#if banning && !mine}
          <div class="banform" data-testid="ban-form">
            <p class="small">Ban {server.displayName(token)}? This identity can't come back.</p>
            <input class="input small" bind:value={banReason} maxlength="300" placeholder="Reason (optional)" aria-label="Reason" />
            <label class="small share"><input type="checkbox" bind:checked={banShare} /> <span>Share this ban <small class="faint">Servers that follow your ban list see this account and the reason.</small></span></label>
            <div class="row"><button class="btn small" onclick={() => (banning = false)}>Cancel</button><button class="btn small danger" onclick={ban} data-testid="ban-go">Ban</button></div>
          </div>
        {/if}
        {#if err}<div class="error-text">{err}</div>{/if}
        {#if done}<div class="ok">{done}</div>{/if}
      </div>
    {/if}
  {/if}
  </ProfileCard>
</div>
<button class="scrim" aria-label="Close" onclick={onclose}></button>

<style>
  .play { font-size: 0.8125rem; display: grid; gap: 2px; }
  .play .lbl { display: flex; align-items: center; gap: 5px; color: var(--db-ok); }
  .card { position: fixed; z-index: 40; width: 320px; max-height: calc(100vh - 16px); overflow-y: auto; background: var(--db-rail); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); box-shadow: var(--db-shadow); overflow-x: hidden; }
  .scrim { position: fixed; inset: 0; z-index: 39; background: none; border: 0; cursor: default; }
  .sec { padding: 10px 16px; border-top: 1px solid color-mix(in srgb, var(--db-border) 70%, transparent); }
  .roles { display: flex; flex-wrap: wrap; gap: 4px; margin-bottom: 8px; }
  .tag i { width: 8px; height: 8px; border-radius: 50%; display: inline-block; }
  .small { font-size: 0.75rem; }
  .tok { border: 0; background: none; padding: 4px 0 0; font-size: 0.6875rem; display: flex; align-items: center; gap: 4px; }
  .mod .row { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
  .input.small { padding: 4px 6px; font-size: 0.8125rem; width: auto; flex: 1; }
  details summary { cursor: pointer; color: var(--db-text-2); font-size: 0.8125rem; }
  .ok { color: var(--db-ok); font-size: 0.8125rem; margin-top: 4px; }
  .frow { display: flex; align-items: center; gap: 8px; margin: 6px 0 2px; }
  .banform { display: grid; gap: 6px; margin-top: 8px; padding: 8px; border-radius: var(--db-radius); background: var(--db-surface-2); }
  .banform p { margin: 0; }
  .banform .share { display: flex; gap: 6px; align-items: flex-start; }
  .banform .share small { display: block; }
  .banform .share input { accent-color: var(--db-accent); margin-top: 3px; }
  .look { display: flex; gap: 8px; align-items: flex-start; font-size: 0.8125rem; color: var(--db-text-2); }
  .look.warn { color: var(--db-warn); }
  .look.warn b { color: var(--db-text); }
</style>
