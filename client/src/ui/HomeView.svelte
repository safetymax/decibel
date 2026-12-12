<script lang="ts">
  import FirstSteps from './FirstSteps.svelte'
  import LiveRoomStrip from './LiveRoomStrip.svelte'
  import PosterLockup from './PosterLockup.svelte'
  import NewGroupDialog from './NewGroupDialog.svelte'
  import { convOf } from '../lib/dm/dm.svelte'
  import ServerIcon from './ServerIcon.svelte'
  let updBusy = $state(false)
  let updMsg = $state('')
  import { app } from '../lib/state/app.svelte'
  import type { ServerState, Channel } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { voice, type Participant } from '../lib/voice/voice.svelte'
  import { P } from '../lib/perm'
  import Icon from '../lib/icons/Icon.svelte'
  import { previewText, ago } from '../lib/mentionlist'
  import { upcoming, when, relative, isLive } from '../lib/events'
  import { hour12 } from '../lib/time'
  import MentionsInbox from './MentionsInbox.svelte'
  import SavedInbox from './SavedInbox.svelte'
  import DiscordGuide from './DiscordGuide.svelte'
  import DirectoryView from './DirectoryView.svelte'
  import SafetyView from './SafetyView.svelte'
  import Mark from '../lib/icons/Mark.svelte'
  import Avatar from './Avatar.svelte'
  import SpeakingRing from './SpeakingRing.svelte'
  import Mascot from './Mascot.svelte'
  import UserPanel from './UserPanel.svelte'
  import VoiceBar from './VoiceBar.svelte'
  import FriendsView from './FriendsView.svelte'
  import DmView from './DmView.svelte'
  import FriendAvatar from './FriendAvatar.svelte'
  import SettingsSection from './settings/SettingsSection.svelte'
  import { inbox, filterInbox, inboxCounts, friendsAround, type InboxFilter } from '../lib/home'
  import { openExternal } from '../lib/net/external'
  import type { SectionId } from '../lib/settings-sections'

  const desktop = typeof window !== 'undefined' && !!(window as any).__TAURI__?.core
  const statusText: Record<string, string> = { idle: 'Waiting', connecting: 'Connecting…', verifying: 'Connecting…', joining: 'Joining…', ready: 'Connected', fp_mismatch: 'Server key changed', error: 'Can’t reach it. We’ll keep trying.', closed: 'Asleep? We’ll keep trying.' }

  let greeting = $derived.by(() => {
    const h = new Date().getHours()
    return h < 5 ? 'Still up' : h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening'
  })

  // Voice channels with people in them, across every server.
  let live = $derived(app.servers.flatMap((s) =>
    Object.entries(s.voice).filter(([, ps]) => ps.length > 0).map(([id, ps]) => ({ s, ch: s.channels.find((c) => c.id === Number(id)), people: ps }))
      .filter((x): x is { s: ServerState; ch: Channel; people: Participant[] } => !!x.ch)))

  let unread = $derived(app.servers.flatMap((s) => s.channels.filter((c) => c.kind === 'text' && s.unread[c.id] && !s.mentions.some((m) => m.channel_id === c.id)).map((c) => ({ s, c }))))
  // Re-evaluated every minute so 'in 25 min' / 'live now' stay right.
  let minute = $state(Date.now())
  $effect(() => { const t = setInterval(() => (minute = Date.now()), 60_000); return () => clearInterval(t) })
  let coming = $derived(upcoming(app.servers, minute))
  async function rsvp(s: ServerState, id: number, going: boolean) {
    try { await s.conn.request('event.rsvp', { id, going }) } catch { /* the events dialog shows errors */ }
  }
  // One inbox for everything new (mentions, DMs, groups, unread channels); 'Mentions' keeps the history.
  const FILTERS: [InboxFilter, string][] = [['all', 'All'], ['mentions', 'Mentions'], ['dms', 'Messages'], ['channels', 'Channels']]
  let filter = $state<InboxFilter>('all')
  let rows = $derived(inbox(app.servers, Object.values(app.dm?.friends ?? {}), Object.values(app.dm?.groups ?? {}), (s, id) => app.notifyLevel(s as ServerState, id) === 'none'))
  let counts = $derived(inboxCounts(rows))
  let shown = $derived(filterInbox(rows, counts[filter] ? filter : 'all'))
  let around = $derived(friendsAround(Object.values(app.dm?.friends ?? {}), app.servers))
  let problems = $derived(app.servers.filter((s) => s.status === 'error' || s.status === 'fp_mismatch' || s.status === 'closed'))
  const HOST_URL = 'https://decibelchat.de/host/'
  let peopleInVoice = $derived(live.reduce((n, l) => n + l.people.length, 0))

  let summary = $derived.by(() => {
    const parts: string[] = []
    if (peopleInVoice) parts.push(`${peopleInVoice} ${peopleInVoice === 1 ? 'person' : 'people'} in voice`)
    const nm = app.servers.reduce((n, s) => n + s.mentions.length, 0)
    if (nm) parts.push(`${nm} ${nm === 1 ? 'mention' : 'mentions'} for you`)
    const nd = counts.dms
    if (nd) parts.push(`${nd} ${nd === 1 ? 'chat' : 'chats'} with new messages`)
    if (unread.length) parts.push(`${unread.length} unread ${unread.length === 1 ? 'channel' : 'channels'}`)
    return parts.length ? parts.join(' · ') : 'All quiet. Nothing new for you.'
  })

  function names(s: ServerState, ps: Participant[]) {
    const n = ps.map((p) => s.displayName(p.token))
    return n.length <= 3 ? n.join(', ') : `${n.slice(0, 2).join(', ')} and ${n.length - 2} more`
  }

  const preview = previewText

  let dmGroups = $derived(Object.values(app.dm?.groups ?? {}).sort((a, b) => b.lastAt - a.lastAt))
  let newGroup = $state(false)
  let dmFriends = $derived(Object.values(app.dm?.friends ?? {}).filter((f) => f.state === 'friend').sort((a, b) => b.lastAt - a.lastAt))
  let requests = $derived(Object.values(app.dm?.friends ?? {}).filter((f) => f.state === 'incoming').length)
  let hv = $derived(app.homeView)
  let mentionCount = $derived(app.servers.reduce((n, s) => n + s.mentions.length, 0))
  // Single settings sections open right here in Home (first steps, guides) instead of jumping into Settings.
  function setup(id: SectionId) { app.homeView = { kind: 'setup', section: id } }
  function openServer(s: ServerState) { app.activeHost = s.hostPort; app.view = 'chat' }
  function canJoin(s: ServerState, ch: Channel) { return s.voiceEnabled && s.can(P.CONNECT, ch.id) }
  function isHere(s: ServerState, ch: Channel) { return voice.server === s && voice.channelId === ch.id }

  // One featured room (Poster strip): your current call first, otherwise the busiest room you may join.
  // Every other room stays listed in its original order; long lists fold behind an explicit "Show all".
  let feature = $derived.by(() => {
    const cur = live.find((l) => isHere(l.s, l.ch))
    if (cur) return cur
    return [...live].sort((a, b) => Number(canJoin(b.s, b.ch)) - Number(canJoin(a.s, a.ch)) || b.people.length - a.people.length)[0]
  })
  let others = $derived(live.filter((l) => l !== feature))
  const ROOMS = 4
  let allRooms = $state(false)
  let shownOthers = $derived(allRooms ? others : others.slice(0, ROOMS))
</script>

<aside class="side" aria-label="Home navigation">
  <div class="side-hdr"><Mark size={22} /> <span>Home</span></div>
  <nav class="nav">
    <button class="nv" class:active={hv.kind === 'overview'} onclick={() => (app.homeView = { kind: 'overview' })}><Icon name="sparkle" size={16} /> Overview</button>
    <button class="nv" class:active={hv.kind === 'friends'} onclick={() => (app.homeView = { kind: 'friends' })}><Icon name="users" size={16} /> Friends {#if requests}<span class="nbadge" title="Friend requests">{requests}</span>{/if}</button>
    <button class="nv" class:active={hv.kind === 'mentions'} onclick={() => (app.homeView = { kind: 'mentions' })}><Icon name="at" size={16} /> Mentions {#if mentionCount}<span class="nbadge" title="Unread mentions">{mentionCount}</span>{/if}</button>
    <button class="nv" class:active={hv.kind === 'saved'} onclick={() => (app.homeView = { kind: 'saved' })}><Icon name="bookmark" size={16} /> Saved</button>
    <button class="nv" onclick={() => (app.joinOpen = true)}><Icon name="plus" size={16} /> Join a server</button>
    <button class="nv" class:active={hv.kind === 'directories'} onclick={() => (app.homeView = { kind: 'directories' })}><Icon name="search" size={16} /> Find communities</button>
    {#if dmFriends.length || dmGroups.length}
      <div class="nv-sep sep-row">Direct messages <button class="icon-btn tiny" title="New group" aria-label="New group" onclick={() => (newGroup = true)}><Icon name="plus" size={14} /></button></div>
      {#each dmGroups as g (g.id)}
        <button class="nv dmr" class:active={hv.kind === 'dm' && hv.friend === convOf(g.id)} class:unread={g.unread > 0} onclick={() => (app.homeView = { kind: 'dm', friend: convOf(g.id) })}>
          <span class="gav"><Icon name="users" size={14} /></span><span class="dn">{g.name}<small class="faint"> · {g.members.length}</small></span>{#if g.unread}<span class="nbadge">{g.unread}</span>{/if}
        </button>
      {/each}
      {#each dmFriends as f (f.account)}
        <button class="nv dmr" class:active={hv.kind === 'dm' && hv.friend === f.account} class:unread={f.unread > 0} onclick={() => (app.homeView = { kind: 'dm', friend: f.account })}>
          <FriendAvatar account={f.account} name={f.name} size={24} /><span class="dn">{f.name}</span>{#if f.unread}<span class="nbadge">{f.unread}</span>{/if}
        </button>
      {/each}
    {/if}
    <div class="nv-sep">Your setup</div>
    <!-- One Settings entry (UX review P3); first steps and guides still open single sections right here in Home. -->
    <button class="nv" class:active={hv.kind === 'setup'} onclick={() => app.openSettings(hv.kind === 'setup' ? hv.section : 'profile')} data-testid="home-settings"><Icon name="settings" size={16} /> Settings</button>
    <button class="nv" class:active={hv.kind === 'safety'} onclick={() => (app.homeView = { kind: 'safety' })}><Icon name="shield" size={16} /> Safety</button>
    <button class="nv" class:active={hv.kind === 'discord'} onclick={() => (app.homeView = { kind: 'discord' })}><Icon name="help" size={16} /> Coming from Discord</button>
  </nav>
  <VoiceBar />
  <UserPanel />
</aside>

{#if hv.kind === 'friends'}
  <main class="pane"><FriendsView /></main>
{:else if hv.kind === 'mentions'}
  <main class="pane"><MentionsInbox /></main>
{:else if hv.kind === 'saved'}
  <main class="pane"><SavedInbox /></main>
{:else if hv.kind === 'discord'}
  <main class="pane"><DiscordGuide /></main>
{:else if hv.kind === 'directories'}
  <main class="pane"><DirectoryView /></main>
{:else if hv.kind === 'safety'}
  <main class="pane"><SafetyView /></main>
{:else if hv.kind === 'setup'}
  {@const sid = hv.section}
  <main class="pane setup"><div class="setup-wrap">{#key sid}<SettingsSection id={sid} go={setup} allSettings={() => app.openSettings(sid)} />{/key}</div></main>
{:else if hv.kind === 'dm'}
  <main class="pane">{#key hv.friend}<DmView friend={hv.friend} />{/key}</main>
{:else}
<main class="home">
  <div class="wrap">
    {#if app.servers.length === 0}
      <section class="first poster" aria-labelledby="first-h">
        <PosterLockup />
        <div class="p-copy">
          <p class="p-kicker">Self-hosted voice and chat</p>
          <h1 id="first-h">Welcome, {app.activeAccount?.label}. Your server. Your sound.</h1>
          <p class="p-lead">One friend runs the server. Everyone else joins with an invite. Talk, chat and share your screen on Decibel.</p>
          <div class="p-cta">
            <button class="btn primary" onclick={() => (app.joinOpen = true)}><Icon name="link" size={16} /> Join with an invite</button>
            <a class="btn outline" href={HOST_URL} target="_blank" rel="noopener noreferrer" onclick={(e) => { if (openExternal(HOST_URL)) e.preventDefault() }}><Icon name="layers" size={16} /> Run a server</a>
          </div>
        </div>
      </section>

      <div class="first-calm">
        <section class="how" aria-labelledby="how-h">
          <h2 id="how-h">How joining works</h2>
          <ol class="steps">
            <li><b>Get an invite.</b> Ask the person who runs a server for an invite link. It starts with <code>decibel://</code>.</li>
            <li><b>Check, then join.</b> Paste it. Before you join you see the server’s key, what the host can read, what it keeps and its rules.</li>
            <li><b>Talk.</b> The host can read channel posts and can technically hear voice. Direct and group messages are end-to-end encrypted.</li>
          </ol>
        </section>
        <section class="recover" aria-labelledby="rec-h">
          <h2 id="rec-h">Your account lives on this device</h2>
          <p>There is no email or password reset. A backup file brings the account back if this device breaks.</p>
          <button class="btn" onclick={() => setup('accounts')}><Icon name="download" size={16} /> Back up my account</button>
          <p class="faint small">Hosting instead? The Decibel server program runs on any computer that stays on and walks you through the setup.</p>
        </section>
      </div>
    {:else}
      <header class="hdr">
        <h1>{greeting}, {app.activeAccount?.label}{greeting === 'Still up' ? '?' : ''}</h1>
        <p class="sum">{summary}</p>
      </header>

      <section class="hang" aria-label="Hanging out now">
        <h2 class="vh">Hanging out now</h2>
        {#if feature}
          <ul class="cards">
            <LiveRoomStrip s={feature.s} ch={feature.ch} people={feature.people} here={isHere(feature.s, feature.ch)} canJoin={canJoin(feature.s, feature.ch)} names={names(feature.s, feature.people)} />
          </ul>
        {:else}
          <p class="quiet"><Icon name="speaker" size={16} /> <span>Nobody is in voice right now. Join a voice channel on a server and friends will see you here.</span></p>
        {/if}
        {#if others.length}
          <h3 class="sub-h">Other rooms <small class="faint">{others.length}</small></h3>
          <ul class="rooms">
            {#each shownOthers as { s, ch, people } (s.hostPort + ch.id)}
              {@const here = isHere(s, ch)}
              <li class="vcard room" class:here>
                <span class="mini-srv"><ServerIcon server={s} size={28} /></span>
                <span class="vwhere"><b><Icon name="speaker" size={14} /> <span class="rn">{ch.name}</span></b><small class="faint">{s.server.name} · {names(s, people)}</small></span>
                <span class="people sm">
                  {#each people.slice(0, 5) as p (p.token)}
                    <span class="pp" title={s.displayName(p.token)}><SpeakingRing speaking={p.speaking && !p.muted && !p.server_muted} size={26}><Avatar server={s} token={p.token} size={26} /></SpeakingRing></span>
                  {/each}
                  {#if people.length > 5}<span class="more">+{people.length - 5}<span class="vh"> more</span></span>{/if}
                </span>
                {#if here}
                  <span class="tag ok">You’re here</span>
                {:else if canJoin(s, ch)}
                  <button class="btn small" aria-label="Join {ch.name} on {s.server.name}" onclick={() => voice.join(s, ch.id)}><Icon name="speaker" size={14} /> Join</button>
                {/if}
              </li>
            {/each}
          </ul>
          {#if others.length > ROOMS}
            <button class="lnk more-rooms" aria-expanded={allRooms} onclick={() => (allRooms = !allRooms)}>{allRooms ? 'Show fewer rooms' : `Show all ${others.length} rooms`}</button>
          {/if}
        {/if}
        {#if around.length}
          <h3 class="sub-h">Friends around</h3>
          <ul class="around" aria-label="Friends online">
            {#each around as { f, s, playing } (f.account)}
              <li><button class="fr" title="Message {f.name}" onclick={() => (app.homeView = { kind: 'dm', friend: f.account })}>
                <span class="fav"><FriendAvatar account={f.account} name={f.name} size={28} /><i class="on" aria-hidden="true"></i></span>
                <span class="ft"><b>{f.name}</b><small class="faint">{playing ? `Playing ${playing}` : `Online on ${s.server.name}`}</small></span>
              </button></li>
            {/each}
          </ul>
        {/if}
      </section>

      <div class="cols">
        <section class="inbox" aria-label="Inbox">
          <div class="sec-hdr">
            <h2 class="inbox-h">Inbox</h2>
            {#if counts.all}
              <div class="filters" role="group" aria-label="Show">
                {#each FILTERS as [id, label] (id)}
                  {#if id === 'all' || counts[id]}
                    <button class="flt" class:sel={filter === id} aria-pressed={filter === id} onclick={() => (filter = id)}>{label} <small>{counts[id]}</small></button>
                  {/if}
                {/each}
              </div>
            {/if}
          </div>
          {#if shown.length === 0}
            <div class="caught"><Mascot pose="caughtup" size={56} /><p class="empty">All caught up. Nothing new in mentions, messages or channels. <button class="lnk" onclick={() => (app.homeView = { kind: 'mentions' })}>Older mentions</button></p></div>
          {:else}
            <ul class="rows">
              {#each shown as r (r.key)}
                <li>
                  {#if r.kind === 'mention'}
                    {@const ch = r.s.channels.find((c) => c.id === r.m.channel_id)}
                    <button class="row mention" onclick={() => app.openChannel(r.s, r.m.channel_id)}>
                      <Avatar server={r.s} token={(r.m as Message).author} size={32} />
                      <span class="rbody">
                        <span class="rhead"><b style:color={r.s.roleColor((r.m as Message).author) || null}>{r.s.displayName((r.m as Message).author)}</b> <small class="faint">mentioned you in #{ch?.name ?? '?'} · {r.s.server.name}</small><small class="when faint">{ago(r.at)}</small></span>
                        <span class="rtext">{preview(r.s, r.m as Message)}</span>
                      </span>
                    </button>
                  {:else if r.kind === 'dm'}
                    {@const last = (app.dm?.messages[r.f.account] ?? []).at(-1)}
                    <button class="row" onclick={() => (app.homeView = { kind: 'dm', friend: r.f.account })}>
                      <FriendAvatar account={r.f.account} name={r.f.name} size={32} />
                      <span class="rbody">
                        <span class="rhead"><b>{r.f.name}</b> <small class="faint">direct message · {r.f.unread} new</small><small class="when faint">{ago(r.at)}</small></span>
                        <span class="rtext">{last?.text ?? ''}</span>
                      </span>
                    </button>
                  {:else if r.kind === 'group'}
                    {@const last = (app.dm?.messages[convOf(r.g.id)] ?? []).at(-1)}
                    <button class="row" onclick={() => (app.homeView = { kind: 'dm', friend: convOf(r.g.id) })}>
                      <span class="gav big"><Icon name="users" size={16} /></span>
                      <span class="rbody">
                        <span class="rhead"><b>{r.g.name}</b> <small class="faint">group · {r.g.unread} new</small><small class="when faint">{ago(r.at)}</small></span>
                        <span class="rtext">{last?.text ?? ''}</span>
                      </span>
                    </button>
                  {:else}
                    <button class="row chan" onclick={() => app.openChannel(r.s, r.c.id)}>
                      <span class="cico"><Icon name="hash" size={16} /></span>
                      <span class="rbody"><span class="rhead"><b>{r.c.name}</b> <small class="faint">{r.s.server.name}</small></span><span class="rtext faint">New messages</span></span>
                    </button>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
        </section>

        <aside class="side-col">
          {#if coming.length}
            <section>
              <h2>Coming up</h2>
              <ul class="events">
                {#each coming as { s, e } (s.hostPort + e.id)}
                  {@const going = e.going.includes(s.token)}
                  {@const live = isLive(e, minute)}
                  <li class="erow" class:live>
                    <span class="ebody"><b>{e.title}</b><span class="ewhen"><small class="rel">{relative(e, minute)}</small><small class="faint"> · {when(e.starts_at, minute, undefined, hour12())}</small></span><small class="faint">{s.server.name} · {e.going.length} going</small></span>
                    <button class="btn small" class:primary={!going} onclick={() => rsvp(s, e.id, !going)}>{going ? 'Not going' : "I'm going"}</button>
                  </li>
                {/each}
              </ul>
            </section>
          {/if}
          {#if problems.length}
            <section>
              <h2>Can’t reach</h2>
              <ul class="probs">
                {#each problems as s (s.hostPort)}
                  {@const bad = s.status === 'error' || s.status === 'fp_mismatch'}
                  <li><button class="prob" onclick={() => openServer(s)}>
                    <span class="srv-ico"><ServerIcon server={s} size={28} /></span>
                    <span class="lbl"><b>{s.server.name || s.hostPort}</b><small class:bad class="st">{statusText[s.status] ?? s.status}</small></span>
                  </button></li>
                {/each}
              </ul>
            </section>
          {/if}
          <section>
            <h2>Do something</h2>
            <ul class="quick">
              <li><button class="q" onclick={() => (app.joinOpen = true)}><Icon name="link" size={16} /> Join a server</button></li>
              <li><button class="q" onclick={() => (app.homeView = { kind: 'friends' })}><Icon name="users" size={16} /> Add a friend</button></li>
              <li><a class="q" href={HOST_URL} target="_blank" rel="noopener noreferrer" onclick={(e) => { if (openExternal(HOST_URL)) e.preventDefault() }}><Icon name="layers" size={16} /> Host your own server</a></li>
              <!-- Recovery stays reachable even after First steps is hidden or done. -->
              <li><button class="q" onclick={() => setup('accounts')}><Icon name="download" size={16} /> <span class="lbl"><span>Account backup</span>{#if !app.settings.backedUp}<small class="st">Not backed up yet</small>{/if}</span></button></li>
            </ul>
          </section>
        </aside>
      </div>

      <div class="setup-below"><FirstSteps /></div>
    {/if}
    <footer class="ver faint">Decibel {__APP_VERSION__} · {desktop ? 'desktop app' : 'web client'} · <button class="lnk" onclick={() => app.openSettings('whatsnew')}>What's new</button> · <button class="lnk" disabled={updBusy} onclick={async () => { updBusy = true; updMsg = await app.checkUpdate(); if (app.updateLater === 'web' || app.updateLater === app.update?.version) app.updateLater = null; updBusy = false }}>{updBusy ? 'Checking…' : 'Check for updates'}</button>{#if updMsg} <span>{updMsg}</span>{/if}</footer>
  </div>
</main>
{/if}

{#if newGroup}<NewGroupDialog onclose={() => (newGroup = false)} />{/if}

<style>
  .ver { margin-top: 28px; font-size: 0.75rem; text-align: center; }
  .ver .lnk { border: 0; background: none; padding: 0; color: inherit; text-decoration: underline; font: inherit; cursor: pointer; }
  .side { width: var(--db-sidebar-width); flex: none; background: var(--db-surface); display: flex; flex-direction: column; min-height: 0; position: relative; }
  .side-hdr { display: flex; align-items: center; gap: 8px; height: 48px; padding: 0 14px; border-bottom: 1px solid var(--db-border); font: 600 1rem var(--db-font-name); }
  .nav { flex: 1; overflow-y: auto; padding: 8px 6px; display: flex; flex-direction: column; gap: 1px; }
  .nv { display: flex; align-items: center; gap: 10px; border: 0; background: none; padding: 7px 10px; border-radius: var(--db-radius-sm); color: var(--db-text-2); text-align: left; }
  .nv:hover { background: var(--db-hover); color: var(--db-text); }
  .nv.active { background: var(--db-surface-3); color: var(--db-text); }
  .nv-sep { font-size: 0.6875rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.08em; color: var(--db-text-3); padding: 14px 10px 4px; }

  .pane { flex: 1; min-width: 0; display: flex; flex-direction: column; background: var(--db-bg); }
  .pane.setup { overflow-y: auto; }
  .setup-wrap { padding: 28px 36px 60px; max-width: 860px; width: 100%; box-sizing: border-box; }
  .nbadge { margin-left: auto; min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px; background: var(--db-highlight); color: var(--db-mention); font-size: 0.6875rem; font-weight: 700; display: inline-grid; place-items: center; }
  .dmr { padding: 5px 10px; }
  .dmr.unread { color: var(--db-text); font-weight: 600; }
  .dn { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .home { flex: 1; min-width: 0; overflow-y: auto; background: var(--db-bg); }
  .wrap { max-width: 1120px; padding: 24px 32px 48px; box-sizing: border-box; }
  @media (max-width: 720px) { .wrap { padding: 20px 16px 40px; } }
  h1 { margin: 0; font: 650 2rem/1.15 var(--db-font-display); letter-spacing: -0.02em; overflow-wrap: anywhere; }
  .sum { margin: 4px 0 0; color: var(--db-text-2); }
  .hdr { margin-bottom: 18px; }
  .vh { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0; }
  .sub-h { margin: 16px 0 8px; font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--db-text-3); font-weight: 700; display: flex; gap: 6px; align-items: baseline; }
  .quiet { display: flex; align-items: center; gap: 8px; margin: 0; padding: 10px 12px; border: 1px dashed var(--db-border); border-radius: var(--db-radius-lg); color: var(--db-text-2); font-size: 0.875rem; }
  .quiet :global(svg) { flex: none; color: var(--db-text-3); }
  .setup-below { margin-top: 8px; }
  h2 { margin: 0 0 10px; font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--db-text-3); font-weight: 700; }
  section { margin-bottom: 26px; }
  .caught { display: flex; align-items: center; gap: 14px; padding: 10px 0; }
  .empty { margin: 0; color: var(--db-text-3); font-size: 0.875rem; }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) 280px; gap: 36px; align-items: start; }
  @media (max-width: 1000px) { .cols { grid-template-columns: 1fr; gap: 0; } }
  .hang { margin-bottom: 26px; }

  .cards { list-style: none; padding: 0; margin: 0; }
  .rooms { list-style: none; padding: 0; margin: 0; display: grid; gap: 2px; }
  .vcard.room { display: flex; align-items: center; gap: 12px; padding: 8px 10px; border-radius: var(--db-radius-sm); border: 1px solid transparent; }
  .vcard.room:hover { background: var(--db-hover); }
  .vcard.room.here { border-color: color-mix(in srgb, var(--db-ok) 55%, var(--db-border)); }
  .mini-srv { width: 28px; height: 28px; flex: none; border-radius: var(--db-shape-server); display: grid; place-items: center; background: var(--db-surface-3); font: 600 0.6875rem var(--db-font-name); }
  .vwhere { flex: 1; min-width: 0; display: flex; flex-direction: column; line-height: 1.3; }
  .vwhere b { display: flex; align-items: center; gap: 5px; min-width: 0; font-size: 0.9375rem; }
  .vwhere .rn { min-width: 0; overflow-wrap: anywhere; }
  .vwhere small { font-size: 0.75rem; overflow-wrap: anywhere; }
  .tag.ok { color: var(--db-ok); background: color-mix(in srgb, var(--db-ok) 14%, transparent); font-weight: 600; }
  .people { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  .people.sm { flex: none; }
  @media (max-width: 640px) { .people.sm { display: none; } }
  .pp { display: inline-flex; }
  .more { font-size: 0.75rem; color: var(--db-text-3); }
  .more-rooms { margin: 6px 10px 0; font-size: 0.8125rem; }

  .around { list-style: none; padding: 0; margin: 0; display: flex; flex-wrap: wrap; gap: 4px 18px; }
  .fr { display: flex; align-items: center; gap: 8px; border: 0; background: none; padding: 4px 6px 4px 0; color: var(--db-text); text-align: left; border-radius: var(--db-radius-sm); }
  .fr:hover b { text-decoration: underline; }
  .fav { position: relative; display: inline-flex; }
  .fav .on { position: absolute; right: -2px; bottom: -2px; box-shadow: 0 0 0 2px var(--db-bg); }
  .ft { display: flex; flex-direction: column; line-height: 1.2; }
  .ft small { font-size: 0.75rem; }

  .sec-hdr { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin-bottom: 8px; }
  .sec-hdr h2 { margin: 0; }
  .inbox-h { font: 700 1.125rem/1.3 var(--db-font); text-transform: none; letter-spacing: 0; color: var(--db-text); }
  .flt { min-height: 28px; }
  .filters { display: flex; gap: 4px; flex-wrap: wrap; }
  .flt { border: 1px solid var(--db-border); background: none; color: var(--db-text-2); border-radius: 999px; padding: 2px 10px; font-size: 0.8125rem; }
  .flt small { color: var(--db-text-3); }
  .flt:hover { color: var(--db-text); }
  .flt.sel { border-color: var(--db-accent); color: var(--db-text); }
  .rows { list-style: none; padding: 0; margin: 0; border-top: 1px solid var(--db-border); }
  .rows li { border-bottom: 1px solid var(--db-border); }
  .row { width: 100%; display: flex; gap: 12px; align-items: flex-start; border: 0; background: none; text-align: left; padding: 10px 10px; color: var(--db-text); }
  .row:hover { background: var(--db-hover); }
  .row.mention { box-shadow: inset 2px 0 var(--db-highlight); background: color-mix(in srgb, var(--db-mention) 55%, transparent); }
  .row.mention:hover { background: var(--db-mention); }
  .rbody { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .rhead { display: flex; align-items: baseline; gap: 6px; min-width: 0; }
  .rhead small { font-size: 0.75rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .rhead .when { margin-left: auto; flex: none; }
  .rtext { color: var(--db-text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cico { width: 32px; height: 32px; flex: none; display: grid; place-items: center; color: var(--db-text-3); }
  .on { width: 8px; height: 8px; border-radius: 50%; background: var(--db-ok); display: inline-block; }
  .lnk { border: 0; background: none; padding: 0; color: var(--db-accent); font: inherit; cursor: pointer; text-decoration: underline; }

  .side-col section { margin-bottom: 22px; }
  .probs, .quick { list-style: none; padding: 0; margin: 0; display: grid; gap: 2px; }
  .prob, .q { width: 100%; display: flex; align-items: center; gap: 10px; border: 0; background: none; padding: 7px 6px; text-align: left; color: var(--db-text); border-radius: var(--db-radius-sm); text-decoration: none; font-size: 0.875rem; }
  .prob:hover, .q:hover { background: var(--db-hover); }
  .q { color: var(--db-text-2); }
  .srv-ico { width: 28px; height: 28px; flex: none; border-radius: var(--db-shape-server); display: grid; place-items: center; background: var(--db-surface-3); font: 600 0.75rem var(--db-font-name); }
  .lbl { flex: 1; min-width: 0; display: flex; flex-direction: column; line-height: 1.25; }
  .lbl b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .lbl small { font-size: 0.75rem; }
  .st { color: var(--db-warn); }
  .st.bad { color: var(--db-danger); }

  /* First run: full Poster. Fixed coral/plum/cream pair in every theme; shared controls re-mapped to ink. */
  .poster {
    --pc: var(--db-poster, #ff8069); --pi: var(--db-poster-ink, #29162a); --pp: var(--db-poster-paper, #ffe8b2);
    --db-accent: var(--pi); --db-accent-text: var(--pp);
    background: var(--pc); color: var(--pi); border-radius: 16px; overflow: hidden;
    padding: clamp(16px, 5.5%, 56px); margin: 0 0 24px; display: grid; gap: 8px;
  }
  .poster :global(:focus-visible) { outline: 2px solid var(--pi); outline-offset: 2px; }
  .p-copy { max-width: 46ch; display: grid; gap: 12px; }
  .p-kicker { margin: 0; font-size: 0.8125rem; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; }
  .poster h1 { font: 650 clamp(1.5rem, 3vw, 2.25rem)/1.15 var(--db-font-display); letter-spacing: -0.02em; color: var(--pi); }
  .p-lead { margin: 0; font-size: 1.0625rem; line-height: 1.45; }
  .p-cta { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 4px; }
  .p-cta .btn { min-height: 44px; padding: 10px 18px; font-weight: 700; text-decoration: none; }
  .p-cta .btn.primary { background: var(--pi); color: var(--pp); }
  .p-cta .btn.primary:hover { filter: none; background: color-mix(in srgb, var(--pi) 88%, var(--pc)); }
  .btn.outline { background: transparent; color: var(--pi); border: 1.5px solid var(--pi); }
  .btn.outline:hover { background: rgba(41, 22, 42, 0.08); }
  @media (max-width: 560px) { .p-cta { flex-direction: column; align-items: stretch; } .p-cta .btn { justify-content: center; } }
  .first-calm { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr); gap: 24px; align-items: start; }
  @media (max-width: 900px) { .first-calm { grid-template-columns: 1fr; } }
  .first-calm section { margin: 0; padding: 16px 18px; border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); background: var(--db-surface); }
  .first-calm h2 { font: 700 1rem/1.3 var(--db-font); text-transform: none; letter-spacing: 0; color: var(--db-text); }
  .recover p { margin: 0 0 12px; color: var(--db-text-2); }
  .recover p.faint { margin: 12px 0 0; color: var(--db-text-3); }
  .steps { margin: 0; padding-left: 20px; display: grid; gap: 10px; color: var(--db-text-2); line-height: 1.45; }
  .steps b { color: var(--db-text); }
  .steps code { font-family: var(--db-font-mono); font-size: 0.8125rem; background: var(--db-surface-2); padding: 1px 5px; border-radius: 4px; }
  .small { font-size: 0.8125rem; }
  .sep-row { display: flex; align-items: center; justify-content: space-between; }
  .icon-btn.tiny { padding: 2px; }
  .gav.big { width: 32px; height: 32px; }
  .gav { width: 24px; height: 24px; flex: none; display: grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); color: var(--db-text-2); }
  .events { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--db-border); }
  .erow { display: flex; gap: 10px; align-items: center; padding: 9px 2px; border-bottom: 1px solid var(--db-border); }
  .erow.live { box-shadow: inset 2px 0 var(--db-ok); padding-left: 10px; }
  .ebody { flex: 1; display: flex; flex-direction: column; min-width: 0; }
  .ebody small { font-size: 0.75rem; }
  .ewhen .rel { color: var(--db-text-2); font-weight: 600; }
  .erow.live .ewhen .rel { color: var(--db-ok); }
  .q .lbl { line-height: 1.25; }
  .ebody b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
