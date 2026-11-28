<script lang="ts">
  import ServerIcon from './ServerIcon.svelte'
  import { channelTree } from '../lib/channels'
  import { ChannelDrag } from '../lib/drag.svelte'
  import EventsDialog from './EventsDialog.svelte'
  import { isLive, isOver } from '../lib/events'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState, Channel } from '../lib/state/server.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import UserPanel from './UserPanel.svelte'
  import InviteDialog from './InviteDialog.svelte'
  import { P } from '../lib/perm'
  import { openAdminPanel } from '../lib/openadmin'
  import { openExternal } from '../lib/net/external'
  import { voice } from '../lib/voice/voice.svelte'
  import { screen } from '../lib/voice/screen.svelte'
  import VoiceBar from './VoiceBar.svelte'
  import VoicePeer from './VoicePeer.svelte'
  import ChannelDialog from './ChannelDialog.svelte'
  import JoinQuestions from './JoinQuestions.svelte'
  import type { Onboarding } from '../lib/onboarding'

  let { server }: { server: ServerState } = $props()
  let menu = $state(false)
  // Welcome questions: fetched once per server when it is ready; shown by itself only if not answered yet.
  let welcome = $state<{ ob: Onboarding; picks: string[]; answered: boolean } | null>(null)
  let welcomeOpen = $state(false)
  let welcomeFor = ''
  $effect(() => {
    const hp = server.hostPort
    if (server.status !== 'ready' || welcomeFor === hp) return
    welcomeFor = hp; welcome = null; welcomeOpen = false
    server.conn.request<{ onboarding: Onboarding; picks: string[]; answered: boolean }>('onboarding.get').then((r) => {
      if (server.hostPort !== hp || !r?.onboarding?.questions) return // older servers have no welcome questions
      welcome = { ob: r.onboarding, picks: r.picks ?? [], answered: r.answered }
      if (r.onboarding.enabled && r.onboarding.questions.length && !r.answered) welcomeOpen = true
    }).catch(() => {})
  })
  async function welcomeClosed(answered: boolean) {
    welcomeOpen = false
    if (!answered || !welcome) return
    try { const r = await server.conn.request<{ picks: string[]; answered: boolean }>('onboarding.get'); welcome = { ...welcome, picks: r.picks ?? [], answered: true } } catch { /* keep */ }
  }
  let inviting = $state(false)
  /** Admin panel: a note when it can't open in a browser from here (self-signed servers). */
  let adminNote = $state('')
  /** Owner notices hidden until they change (this session). */
  let hiddenNotices = $state<string[]>([])
  async function openAdmin() {
    menu = false
    adminNote = await openAdminPanel(server)
  }
  let collapsed = $state<Record<number, boolean>>({})

  let tree = $derived(channelTree(server.channels))
  let eventsOpen = $state(false)
  let upcoming = $derived(server.events.filter((e) => !isOver(e)).length)
  let liveCount = $derived(server.events.filter((e) => isLive(e)).length)


  /** Channel kinds this version can show; others come from newer servers. */
  const KNOWN = ['text', 'voice', 'app', 'forum', 'category']
  let current = $derived(app.activeChannel[server.hostPort])
  $effect(() => {
    if (server.channels.length && !server.channels.some((c) => c.id === current && c.kind !== 'voice' && c.kind !== 'category')) {
      const first = server.channels.find((c) => c.kind === 'text')
      if (first) app.activeChannel[server.hostPort] = first.id
    }
  })

  function pick(c: Channel) {
    if (c.kind === 'voice') { joinVoice(c); return }
    screen.room = false
    app.activeChannel[server.hostPort] = c.id; server.markRead(c.id)
  }
  function joinVoice(c: Channel) {
    if (!server.voiceEnabled) { voice.error = 'Voice is turned off on this server.'; return }
    if (!server.can(P.CONNECT, c.id)) { voice.error = "You don't have permission to join this voice channel."; return }
    // Like Discord: clicking a voice channel joins it and shows the call in the main area.
    screen.room = true
    if (!app.settings.triedVoice) app.set('triedVoice', true)
    if (voice.server !== server || voice.channelId !== c.id) voice.join(server, c.id)
  }
  // Channel management in the sidebar (MANAGE_CHANNELS): create, edit, drag to reorder or move.
  let manage = $derived(server.can(P.MANAGE_CHANNELS))
  let dialog = $state<{ channel?: Channel; parentId?: number | null; kind?: 'text' | 'voice' | 'category' } | null>(null)
  // Managers drag whole rows to reorder (no handle: it covered the category arrow). See lib/drag.svelte.ts.
  const drag = new ChannelDrag(() => server)
  function rowDown(e: PointerEvent, c: Channel) {
    if (!manage || (e.target as HTMLElement).closest('.gear')) return
    drag.start(e, c, e.currentTarget as HTMLElement, 6)
  }
  let peerCard = $state<{ token: string; channel: number; x: number; y: number } | null>(null)
  const statusText: Record<string, string> = { connecting: 'Connecting…', verifying: 'Checking server identity…', joining: 'Joining…', error: 'Disconnected', closed: 'Disconnected', idle: '' }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && adminNote) { e.preventDefault(); adminNote = '' } }} />

<aside class="side">
  <button class="head" onclick={() => (menu = !menu)} aria-expanded={menu}>
    {#if server.server.icon}<ServerIcon {server} size={24} />{/if}
    <span class="name">{server.server.name || server.hostPort}</span>
    <Icon name={menu ? 'x' : 'chevron'} size={18} />
  </button>
  {#if menu}
    <div class="menu menu-pop" role="menu">
      {#if server.can(P.MANAGE_SERVER)}<button role="menuitem" onclick={() => { inviting = true; menu = false }}><Icon name="link" size={16} /> Invite people</button>{/if}
      {#if server.canAdmin}<button role="menuitem" onclick={() => { app.view = 'admin'; menu = false }}><Icon name="shield" size={16} /> Server settings{#if server.reportsOpen} <span class="faint">· {server.reportsOpen} {server.reportsOpen === 1 ? 'report' : 'reports'}</span>{/if}</button>{/if}
      {#if server.can(P.MANAGE_SERVER)}<button role="menuitem" onclick={openAdmin} title="Health, load, reachability, invites and logs, in your browser"><Icon name="signal" size={16} /> Admin panel</button>{/if}
      {#if manage}
        <button role="menuitem" onclick={() => { dialog = { parentId: null }; menu = false }}><Icon name="plus" size={16} /> Create channel</button>
        <button role="menuitem" onclick={() => { dialog = { kind: 'category' }; menu = false }}><Icon name="list" size={16} /> Create category</button>
      {/if}
      {#if welcome?.ob.enabled && welcome.ob.questions.length}<button role="menuitem" onclick={() => { welcomeOpen = true; menu = false }}><Icon name="list" size={16} /> Welcome questions</button>{/if}
      <button role="menuitem" onclick={() => { app.view = 'profile'; menu = false }}><Icon name="user" size={16} /> Edit my profile here</button>
      <div class="mlabel faint">Pop-ups from this server</div>
      <div class="seg3" role="group" aria-label="Pop-ups from this server">
        {#each [['all', 'All'], ['mentions', 'Mentions'], ['none', 'Nothing']] as [v, l] (v)}
          <button class:on={(app.settings.chanNotify?.[`${server.hostPort}:*`] ?? 'mentions') === v} onclick={() => app.setNotifyLevel(server, '*', v as 'all' | 'mentions' | 'none')}>{l}</button>
        {/each}
      </div>
      <button role="menuitem" class="danger" onclick={() => confirm(`Leave ${server.server.name}? You will need a new invite to come back.`) && app.leave(server)}><Icon name="door" size={16} /> Leave server</button>
    </div>
  {/if}
  {#if server.status !== 'ready'}
    <div class="status" class:bad={server.status === 'error'}>
      {statusText[server.status] ?? server.status}
      {#if server.error}<br /><small>{server.error.msg ?? server.error.code}</small>{/if}
    </div>
  {/if}
  {#if server.raid}<div class="status bad">Raid lock is on: no new members can join.</div>{/if}
  {#each server.ownerNotices.filter((n) => !hiddenNotices.includes(n.id + n.at)) as n (n.id)}
    <div class="ownote" class:warn={n.level === 'warn'} role="status" data-testid="owner-notice">
      <b>Your server</b>
      <p>{n.text}</p>
      <div class="ownrow"><button class="btn small" onclick={openAdmin}>Open the admin panel</button><button class="btn small ghost" onclick={() => (hiddenNotices = [...hiddenNotices, n.id + n.at])}>Hide</button></div>
    </div>
  {/each}
  <div class="list">
    {#snippet chan(c: Channel)}
      {#if c.kind === 'voice'}
        {@const people = server.voice[c.id] ?? []}
        {@const here = voice.server === server && voice.channelId === c.id}
        <div class="rowwrap {drag.hintClass('chan', c.id)}" class:lifted={drag.dragging === c.id} role="presentation" data-drop={'chan:' + c.id} onpointerdown={(e) => rowDown(e, c)}>
        <button class="ch vc" class:here onclick={() => pick(c)} title={here ? 'You are in this voice channel' : `Join ${c.name}`}>
          <Icon name="speaker" size={16} /><span>{c.name}</span>
          {#if c.user_limit}<span class="faint cnt">{people.length}/{c.user_limit}</span>{/if}
        </button>
        {#if manage}<button class="gear" title="Edit channel" aria-label={`Edit ${c.name}`} onclick={() => (dialog = { channel: c })}><Icon name="settings" size={14} /></button>{/if}
        </div>
        {#if people.length}
          <ul class="peers">
            {#each people as p (p.token)}
              <li><VoicePeer {server} {p} channel={c.id} onopen={(e) => (peerCard = { token: p.token, channel: c.id, x: e.clientX, y: e.clientY })} /></li>
            {/each}
          </ul>
        {/if}
      {:else}
      <div class="rowwrap {drag.hintClass('chan', c.id)}" class:lifted={drag.dragging === c.id} role="presentation" data-drop={'chan:' + c.id} onpointerdown={(e) => rowDown(e, c)}>
      <button class="ch" class:newer={!KNOWN.includes(c.kind)} class:active={c.id === current} class:unread={server.unread[c.id] && c.id !== current} onclick={() => pick(c)}>
        {#if c.kind === 'app'}<span class="appic" title="App channel"><Icon name="app" size={15} /></span>{:else if c.kind === 'forum'}<span class="appic" title="Forum: posts with replies"><Icon name="forum" size={15} /></span>{:else if c.kind === 'wiki'}<span class="appic" title="Wiki: pages"><Icon name="book" size={15} /></span>{:else if c.kind !== 'text'}<span class="appic" title="Needs a newer version of Decibel"><Icon name="help" size={15} /></span>{:else}<i class="mk"></i>{/if}<span>{c.name}</span>
        {#if server.links[c.id]}<span class="faint slow" title={`Linked with ${server.links[c.id].peer_name}`}><Icon name="link" size={14} /></span>{/if}
        {#if c.slowmode_sec > 0}<span class="faint slow" title={`Slowmode: ${c.slowmode_sec}s`}><Icon name="clock" size={14} /></span>{/if}
      </button>
      {#if manage}<button class="gear" title="Edit channel" aria-label={`Edit ${c.name}`} onclick={() => (dialog = { channel: c })}><Icon name="settings" size={14} /></button>{/if}
      </div>
      {/if}
    {/snippet}
    <button class="ch events" onclick={() => (eventsOpen = true)}>
      <Icon name="calendar" size={16} /><span>Events</span>
      {#if liveCount}<span class="live">live</span>{:else if upcoming}<span class="faint cnt">{upcoming}</span>{/if}
    </button>
    {#each tree.loose as c (c.id)}{@render chan(c)}{/each}
    {#each tree.cats as { cat, items } (cat.id)}
      <div class="cathdr {drag.hintClass('cat', cat.id)}" class:lifted={drag.dragging === cat.id} role="presentation" data-drop={'cat:' + cat.id} onpointerdown={(e) => rowDown(e, cat)}>
        <button class="cat" onclick={() => (collapsed[cat.id] = !collapsed[cat.id])}>
          <span class:rot={collapsed[cat.id]}><Icon name="chevron" size={12} stroke={2.5} /></span> {cat.name}
        </button>
        {#if manage}
          <button class="gear" title="Edit category" aria-label={`Edit ${cat.name}`} onclick={() => (dialog = { channel: cat })}><Icon name="settings" size={13} /></button>
          <button class="gear add" title="Create a channel here" aria-label={`Create a channel in ${cat.name}`} onclick={() => (dialog = { parentId: cat.id })}><Icon name="plus" size={15} /></button>
        {/if}
      </div>
      {#if !collapsed[cat.id]}{#each items as c (c.id)}{@render chan(c)}{/each}{/if}
    {/each}
  </div>
  <VoiceBar />
  <UserPanel {server} />
</aside>
{#if dialog}<ChannelDialog {server} channel={dialog.channel ?? null} parentId={dialog.parentId ?? null} kind={dialog.kind ?? 'text'} onclose={() => (dialog = null)} />{/if}
{#if peerCard}
  {#await import('./VoicePeerCard.svelte') then m}
    <m.default {server} token={peerCard.token} channel={peerCard.channel} x={peerCard.x} y={peerCard.y} onclose={() => (peerCard = null)} />
  {/await}
{/if}
{#if inviting}<InviteDialog {server} onclose={() => (inviting = false)} />{/if}
{#if welcomeOpen && welcome}<JoinQuestions {server} ob={welcome.ob} picks={welcome.picks} onclose={welcomeClosed} />{/if}
{#if adminNote}
  <div class="overlay" role="presentation" onclick={(e) => e.target === e.currentTarget && (adminNote = '')}>
    <div class="modal admin-note" role="dialog" aria-modal="true" aria-label="Admin panel">
      <h2>Admin panel</h2>
      <p class="muted">{adminNote}</p>
      <div class="row-end"><button class="btn primary" onclick={() => (adminNote = '')}>OK</button></div>
    </div>
  </div>
{/if}

{#if eventsOpen}<EventsDialog {server} onclose={() => (eventsOpen = false)} />{/if}

<style>
  .admin-note { width: min(460px, 100%); display: grid; gap: 10px; padding: 20px; }
  .admin-note h2 { margin: 0; }
  .row-end { display: flex; justify-content: flex-end; }
  .ch.events { margin-bottom: 6px; }
  .ch.events .live { margin-left: auto; font-size: 0.6875rem; font-weight: 700; color: var(--db-ok); text-transform: uppercase; }
  .ch.events .cnt { margin-left: auto; }
  .side { width: var(--db-sidebar-width); flex: none; background: var(--db-surface); display: flex; flex-direction: column; position: relative; min-height: 0; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 8px; height: 48px; padding: 0 14px; border: 0; border-bottom: 1px solid var(--db-border); background: none; font: 600 1rem var(--db-font-name); text-align: left; }
  .head:hover { background: var(--db-hover); }
  .name { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .menu { position: absolute; top: 56px; left: 8px; right: 8px; z-index: 10; background: var(--db-rail); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 6px; box-shadow: var(--db-shadow); }
  .menu button { display: flex; gap: 10px; align-items: center; width: 100%; border: 0; background: none; padding: 8px 10px; border-radius: 6px; text-align: left; color: var(--db-text-2); }
  .menu button:hover { background: var(--db-accent); color: var(--db-accent-text); }
  .menu .danger { color: var(--db-danger); }
  .menu .danger:hover { background: var(--db-danger); color: #fff; }
  .status { margin: 8px; padding: 8px 10px; border-radius: var(--db-radius); background: var(--db-surface-2); color: var(--db-warn); font-size: 0.8125rem; }
  .status.bad { color: var(--db-danger); }
  .list { flex: 1; overflow-y: auto; padding: 6px 6px; }
  .cat { display: flex; align-items: center; gap: 4px; border: 0; background: none; color: var(--db-text-3); font-size: 0.6875rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.08em; padding: 10px 4px 2px; width: 100%; text-align: left; }
  .cat:hover { color: var(--db-text-2); }
  .rot { display: inline-flex; transform: rotate(-90deg); }
  .ch { display: flex; align-items: center; gap: 8px; width: 100%; border: 0; background: none; padding: 4px 8px; min-height: 30px; border-radius: var(--db-radius-sm); color: var(--db-text-2); text-align: left; }
  .mk { width: 7px; height: 7px; border-radius: 50%; background: var(--db-text-3); flex: none; }
  .ch.active .mk { background: var(--db-accent); }
  .ch.unread .mk { background: var(--db-highlight); }
  .ch span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ch:hover { background: var(--db-hover); color: var(--db-text); }
  .ch.active { background: var(--db-surface-3); color: var(--db-text); }
  .ch.unread { color: var(--db-text); font-weight: 600; }
  .slow { margin-left: auto; display: inline-flex; }
  .vc { color: var(--db-text-2); }
  .vc.here { color: var(--db-ok); }
  .cnt { margin-left: auto; font-size: 0.75rem; font-variant-numeric: tabular-nums; }
  .rowwrap { position: relative; display: flex; align-items: center; border-radius: var(--db-radius-sm); }
  .rowwrap .ch { flex: 1; min-width: 0; }
  .rowwrap.dropbefore, .cathdr.dropbefore { box-shadow: inset 0 2px 0 var(--db-accent); }
  .rowwrap.dropafter, .cathdr.dropafter { box-shadow: inset 0 -2px 0 var(--db-accent); }
  .lifted { opacity: 0.45; }
  .cathdr { position: relative; }
  .gear { display: none; border: 0; background: none; color: var(--db-text-3); padding: 4px; border-radius: 4px; }
  .gear:hover { color: var(--db-text); background: var(--db-hover); }
  .rowwrap:hover .gear, .rowwrap:focus-within .gear, .cathdr:hover .gear, .cathdr:focus-within .gear { display: inline-grid; place-items: center; }
  .rowwrap .gear { position: absolute; right: 4px; }
  .cathdr { display: flex; align-items: center; border-radius: var(--db-radius-sm); }
  .cathdr .cat { flex: 1; }
  .cathdr.dropin { background: var(--db-accent-soft); }
  .cathdr .add { display: inline-grid; place-items: center; }
  .peers { list-style: none; margin: 0 0 4px; padding: 0 0 0 22px; }
  .appic { display: inline-grid; place-items: center; width: 15px; color: var(--db-text-3); }
  .ch.active .appic { color: var(--db-accent); }
  .ch.newer { opacity: 0.6; }
  .mlabel { font-size: 0.75rem; padding: 6px 10px 2px; }
  .seg3 { display: flex; gap: 2px; padding: 2px 8px 6px; }
  .seg3 button { flex: 1; padding: 4px 0; border: 1px solid var(--db-border); background: none; color: var(--db-text-2); font-size: 0.75rem; border-radius: var(--db-radius-sm); }
  .seg3 button.on { background: var(--db-accent-soft); border-color: var(--db-accent); color: var(--db-text); }
  .ownote { margin: 8px 8px 4px; padding: 8px 10px; border-radius: var(--db-radius); background: var(--db-surface-2); border-left: 3px solid var(--db-sky, #9db7d5); font-size: 0.8125rem; display: grid; gap: 4px; }
  .ownote.warn { border-left-color: var(--db-butter, #f3d67a); }
  .ownote p { margin: 0; color: var(--db-text-2); }
  .ownrow { display: flex; gap: 6px; flex-wrap: wrap; }
</style>
