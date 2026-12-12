<script lang="ts">
  const originName = (o: string) => (o === 'discord' ? 'Discord' : o.startsWith('link:') ? o.slice(5) : o)
  const isLink = (o?: string) => !!o?.startsWith('link:')
  import { Stick } from '../lib/stickscroll'
  import Explain from './Explain.svelte'
  import NameText from './NameText.svelte'
  import { hour12, hourStyle } from '../lib/time'
  import { untrack } from 'svelte'
  import { tick } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { groupMessages, type Message } from '../lib/state/messages'
  import MessageItem from './MessageItem.svelte'
  import BotTag from './BotTag.svelte'
  import Composer from './Composer.svelte'
  import Avatar from './Avatar.svelte'
  import MemberCard from './MemberCard.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { server }: { server: ServerState } = $props()
  // Notification level for this channel (bell in the header).
  const LEVELS: ['all' | 'mentions' | 'none', string, string][] = [
    ['all', 'All messages', 'A pop-up for every new message'],
    ['mentions', 'Only mentions', 'When someone mentions you or replies to you'],
    ['none', 'Nothing', 'No pop-ups from this channel'],
  ]
  let bell = $state(false)
  let searchBox: HTMLInputElement | undefined = $state()
  let draft = $state(app.searchText)
  function search() { app.searchText = draft.trim(); if (app.searchText) app.panel = 'search' }
  function togglePanel(p: 'members' | 'pins') { if (p === 'members') app.toggleMembers(); else app.panel = app.panel === p ? 'members' : p }
  // Scroll to a message from search or pins, then highlight it briefly (one soft fade, no blinking).
  $effect(() => {
    const t = app.jumpTarget
    if (!t || t.host !== server.hostPort || t.channel !== chId || !list.some((m) => m.id === t.id)) return
    tick().then(() => {
      const el = scroller?.querySelector(`[data-mid="${t.id}"]`) as HTMLElement | null
      if (!el) return
      sticky.stick = false
      el.scrollIntoView({ block: 'center' })
      el.classList.add('flash')
      setTimeout(() => el.classList.remove('flash'), 1600)
      app.jumpTarget = null
    })
  })
  let chId = $derived(app.activeChannel[server.hostPort])
  let level = $derived(app.notifyLevel(server, chId))
  let channel = $derived(server.channels.find((c) => c.id === chId))
  let list = $derived(server.messages[chId] ?? [])
  let groups = $derived(groupMessages(list))
  let scroller: HTMLDivElement | undefined = $state()
  const sticky = new Stick(() => scroller)
  let replyTo = $state<Message | null>(null)
  let editing = $state<Message | null>(null)
  let card = $state<{ token: string; x: number; y: number } | null>(null)
  let loadingOld = false

  $effect(() => {
    if (chId && server.status === 'ready' && !server.messages[chId]) server.loadHistory(chId).catch(() => {})
  })
  // "New messages" divider: the read mark as it was when the channel was opened.
  let seenUpTo = $state(0)
    $effect(() => {
    const c = chId
    untrack(() => { seenUpTo = server.dividerMark[c] ?? server.readMarks[c] ?? 0; delete server.dividerMark[c] })
  })
  let firstNew = $derived(seenUpTo > 0 ? list.find((m) => m.id > seenUpTo && m.author !== server.token)?.id ?? 0 : 0)
  $effect(() => { chId; sticky.reset(); replyTo = null; editing = null })
  // Opening a chat always lands at the newest message (Max 2026-11-25), the divider just marks where new ones start.
  // Pictures, previews and embeds load after the first scroll and grow the list: while we stick to the bottom,
  // every size change of the content pins it again (otherwise you end up somewhere mid-history).
  let inner: HTMLDivElement | undefined = $state()
  const pin = sticky.pin
  $effect(() => {
    if (!inner || !scroller) return
    return sticky.observe(inner, scroller)
  })
  $effect(() => { list.length; chId; tick().then(pin) })

  async function onScroll() {
    if (!scroller) return
    if (sticky.update()) { server.markRead(chId); delete server.dividerMark[chId] }
    if (scroller.scrollTop < 120 && server.hasMore[chId] && !loadingOld) {
      loadingOld = true
      const h = scroller.scrollHeight
      await server.loadHistory(chId).catch(() => {})
      await tick()
      scroller.scrollTop += scroller.scrollHeight - h
      loadingOld = false
    }
  }

  // Who is typing here (entries expire after 6 s; re-check every second).
  let now = $state(Date.now())
  $effect(() => { const t = setInterval(() => (now = Date.now()), 1000); return () => clearInterval(t) })
  let typers = $derived(Object.entries(server.typing[chId] ?? {}).filter(([, until]) => until > now).map(([t]) => server.displayName(t)))
  let typingText = $derived(typers.length === 0 ? '' : typers.length === 1 ? `${typers[0]} is typing…` : typers.length === 2 ? `${typers[0]} and ${typers[1]} are typing…` : 'Several people are typing…')
  const time = (t: number) => {
    const d = new Date(t), now = new Date()
    const hm = d.toLocaleTimeString([], { hour: hourStyle(), minute: '2-digit', hour12: hour12() })
    return d.toDateString() === now.toDateString() ? `Today at ${hm}` : `${d.toLocaleDateString()} ${hm}`
  }
  const replied = (id: number | null) => (id ? list.find((m) => m.id === id) : undefined)
  function showCard(e: MouseEvent, token: string) { card = { token, x: e.clientX, y: e.clientY } }
</script>

<svelte:window onkeydown={(e) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') { e.preventDefault(); searchBox?.focus(); searchBox?.select() } }} />

<header class="top">
  {#if channel}
    <i class="mk"></i><h1>{channel.name}</h1>
    {#if channel.topic}<span class="topic faint">{channel.topic}</span>{/if}
    {#if server.links[channel.id]}<span class="linked faint" data-testid="linked-note" title="Messages here are also stored on {server.links[channel.id].peer_name}'s server, and theirs here."><Icon name="link" size={13} /> Linked with {server.links[channel.id].peer_name}</span>{/if}
  {/if}
  <div class="grow"></div>
  <div class="bellwrap">
    <button class="icon-btn" class:on={level !== 'mentions'} title="Notifications for this channel: {LEVELS.find((l) => l[0] === level)?.[1]}" aria-expanded={bell} onclick={() => (bell = !bell)}><Icon name={level === 'none' ? 'bell-off' : 'bell'} /></button>
    {#if bell}
      <div class="bellmenu menu-pop" role="menu">
        <div class="faint small mh">Pop-ups for #{channel?.name}</div>
        {#each LEVELS as [v, l, d] (v)}
          <button role="menuitemradio" aria-checked={level === v} onclick={() => { app.setNotifyLevel(server, chId, v); bell = false }}><b>{l}</b><small class="faint">{d}</small></button>
        {/each}
        {#if app.settings.chanNotify?.[`${server.hostPort}:${chId}`]}<button role="menuitem" onclick={() => { app.setNotifyLevel(server, chId, null); bell = false }}><small>Use the server's setting</small></button>{/if}
      </div>
    {/if}
  </div>
  <button class="icon-btn" class:on={app.panel === 'pins'} title="Pinned messages" onclick={() => togglePanel('pins')}><Icon name="pin" /></button>
  <button class="icon-btn" class:on={app.membersShown} title={app.membersShown ? 'Hide member list' : 'Show member list'} data-testid="members-toggle" onclick={() => togglePanel('members')}><Icon name="users" /></button>
  <form class="search" role="search" onsubmit={(e) => { e.preventDefault(); search() }}>
    <Icon name="search" size={15} />
    <input bind:this={searchBox} bind:value={draft} placeholder="Search (Ctrl+F)" aria-label="Search messages" onkeydown={(e) => { if (e.key === 'Escape') { draft = ''; app.searchText = ''; if (app.panel === 'search') app.panel = 'members'; searchBox?.blur() } }} />
  </form>
</header>

<div class="scroll" bind:this={scroller} onscroll={onScroll}>
  <div bind:this={inner}>
  {#if channel}
    {#if !server.hasMore[chId] && server.messages[chId]}
      <div class="start">
        <h2>Welcome to #{channel.name}</h2>
        <p class="muted">This is the start of the channel. {#if channel.slowmode_sec} Slowmode is on: one message every {channel.slowmode_sec} seconds.{/if} Who can read it? <Explain topic="hostReads" size={14} /></p>
      </div>
    {/if}
    {#if !server.messages[chId]}
      <!-- First history page still loading: static placeholder rows (no shimmer). -->
      <div class="skel" aria-busy="true" aria-label="Loading messages">
        {#each [62, 38, 80, 51, 70, 44] as w, i}
          <div class="sk-row"><span class="sk-av"></span><span class="sk-lines"><i style:width="{18 + (i % 3) * 6}%"></i><i style:width="{w}%"></i></span></div>
        {/each}
      </div>
    {/if}
    {#each groups as g (g.messages[0].id)}
      {@const first = g.messages[0]}
      {@const r = replied(first.reply_to)}
      {#if first.id === firstNew}<div class="newdiv" role="separator"><span>New messages</span></div>{/if}
      <article class="group">
        {#if first.reply_to}
          <div class="replyline faint"><Icon name="reply" size={14} />
            {#if r}<b style:color={server.roleColor(r.author) || null}>{server.authorName(r)}</b> <span class="snip">{r.body.slice(0, 120)}</span>{:else}<i>Original message not loaded</i>{/if}
          </div>
        {/if}
        {#if server.isStandIn(g) && g.origin}
          <span class="av hook imported" title={isLink(g.origin) ? `From ${originName(g.origin)} (linked channel)` : `Moved over from ${originName(g.origin)}`} style:width={app.settings.compact ? '28px' : '40px'} style:height={app.settings.compact ? '28px' : '40px'}>{(g.webhook ?? '?').slice(0, 1).toUpperCase()}</span>
        {:else if server.isStandIn(g)}
          <span class="av hook" title="Posted by a webhook" style:width={app.settings.compact ? '28px' : '40px'} style:height={app.settings.compact ? '28px' : '40px'}><Icon name="link" size={app.settings.compact ? 14 : 18} /></span>
        {:else}
          <button class="av" onclick={(e) => showCard(e, g.author)} oncontextmenu={(e) => { e.preventDefault(); showCard(e, g.author) }} aria-label="Show profile"><Avatar {server} token={g.author} size={app.settings.compact ? 28 : 40} /></button>
        {/if}
        <div class="meta">
          {#if server.isStandIn(g) && g.origin}<span class="author">{g.webhook}</span><span class="hooktag" title={isLink(g.origin) ? `Written on ${originName(g.origin)}, in the channel linked with this one` : `Written on ${originName(g.origin)} before this server moved here. This is their name there; they may not have joined here yet.`}>{isLink(g.origin) ? 'via' : 'from'} {originName(g.origin)}</span>
          {:else if server.isStandIn(g)}<span class="author">{g.webhook}</span><span class="hooktag" title="Posted by a tool through a webhook, not by a member">Webhook</span>
          {:else}<button class="author" style:color={server.roleColor(g.author) || null} onclick={(e) => showCard(e, g.author)} oncontextmenu={(e) => { e.preventDefault(); showCard(e, g.author) }}><NameText {server} token={g.author} fallbackColor={server.roleColor(g.author) || null} /></button><BotTag {server} token={g.author} />{#if g.origin}<span class="hooktag" title="Written on {originName(g.origin)} as {g.webhook}, before this server moved here">from {originName(g.origin)}</span>{/if}{/if}
          <time class="faint" datetime={new Date(g.start).toISOString()}>{time(g.start)}</time>
        </div>
        {#each g.messages as m (m.id)}
          {#if m.id === firstNew && m !== first}<div class="newdiv inner" role="separator"><span>New messages</span></div>{/if}
          <MessageItem {server} {m} onreply={(x) => (replyTo = x)} onedit={(x) => (editing = x)} />
        {/each}
      </article>
    {/each}
  {:else}
    <div class="start"><p class="muted">Pick a channel on the left.</p></div>
  {/if}
  </div>
</div>

{#if channel}
  <div class="typing" aria-live="polite">{typingText}</div>
  <Composer {server} {channel} bind:replyTo bind:editing typeToFocus />
{/if}
{#if card}<MemberCard {server} token={card.token} x={card.x} y={card.y} onclose={() => (card = null)} />{/if}

<style>
  .av.hook.imported { font: 600 0.9375rem var(--db-font-name); color: var(--db-text-2); }
  .newdiv.inner { grid-column: 1 / -1; }
  .newdiv { padding: 0 16px; display: flex; align-items: center; gap: 8px; margin: 6px 0 4px; color: var(--db-accent); font-size: 0.7188rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.05em; }
  .newdiv::after { content: ''; flex: 1; height: 1px; background: var(--db-accent); opacity: 0.6; }
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 8px; padding: 0 12px 0 16px; border-bottom: 1px solid var(--db-border); color: var(--db-text-2); }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0; color: var(--db-text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; flex: 0 1 auto; }
  .top > :global(*) { flex-shrink: 0; }
  .top > h1, .top > .topic, .top > .linked { flex-shrink: 1; }
  .top > .search { flex-shrink: 6; }
  .top .mk { width: 8px; height: 8px; border-radius: 50%; background: var(--db-accent); }
  .topic { min-width: 0; font-size: 0.875rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding-left: 10px; border-left: 1px solid var(--db-border); }
  .grow { flex: 1; }
  .typing { height: 18px; flex: none; padding: 0 16px; font-size: 0.7812rem; color: var(--db-text-3); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .search { display: flex; align-items: center; gap: 6px; height: 30px; width: 180px; min-width: 34px; padding: 0 8px; background: var(--db-rail); border-radius: var(--db-radius-sm); color: var(--db-text-3); transition: width 140ms ease; }
  .search:focus-within { width: 260px; color: var(--db-text-2); }
  :global([data-reduce-motion]) .search { transition: none; }
  .search input { flex: 1; min-width: 0; border: 0; background: none; outline: none; color: var(--db-text); font: inherit; font-size: 0.875rem; }
  .on { color: var(--db-text); }
  .scroll { flex: 1; overflow-y: auto; overflow-anchor: none; padding: 8px 0 6px; }
  .start { padding: 16px 16px 20px; }
  .start h2 { margin: 8px 0 4px; font: 650 1.5rem/1.15 var(--db-font-display); overflow-wrap: anywhere; }
  .start::before { content: ''; display: block; width: 32px; height: 4px; background: var(--db-accent); border-radius: 2px; }
  .start p { margin: 0; }
  .group { position: relative; margin-top: 8px; }
  /* Above the message rows: their hover/mention backgrounds span the full width and would paint over it. */
  .av { position: absolute; z-index: 1; left: 16px; top: 2px; border: 0; padding: 0; background: none; border-radius: 50%; }
  .group:has(.replyline) .av { top: 24px; }
  /* Compact messages (Settings > Appearance): smaller pictures, less space. */
  :global(html[data-compact]) .group { margin-top: 3px; }
  :global(html[data-compact]) .meta, :global(html[data-compact]) .replyline { padding-left: 56px; }
  :global(html[data-compact]) .group :global(.msg) { padding-left: 56px; }
  .meta { padding: 0 16px 0 72px; display: flex; align-items: baseline; gap: 8px; }
  .author { border: 0; background: none; padding: 0; font: 600 0.9375rem var(--db-font-name); color: var(--db-text); }
  .author:hover { text-decoration: underline; }
  span.author:hover { text-decoration: none; }
  .av.hook { display: grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--db-surface-3); color: var(--db-text-2); }
  .hooktag { font-size: 0.6875rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; padding: 0 5px; border-radius: var(--db-radius-sm); background: var(--db-surface-3); color: var(--db-text-2); }
  time { font-size: 0.75rem; }
  .replyline { display: flex; gap: 6px; align-items: center; padding: 0 16px 2px 72px; font-size: 0.8125rem; overflow: hidden; white-space: nowrap; }
  .snip { overflow: hidden; text-overflow: ellipsis; }
  .skel { display: flex; flex-direction: column; justify-content: flex-end; min-height: 100%; gap: 12px; padding: 8px 0; }
  .sk-row { display: flex; gap: 16px; padding: 0 16px; }
  .sk-av { width: 40px; height: 40px; flex: none; border-radius: var(--db-shape-avatar); background: var(--db-surface-2); }
  .sk-lines { flex: 1; display: flex; flex-direction: column; gap: 6px; padding-top: 4px; }
  .sk-lines i { display: block; height: 12px; border-radius: var(--db-radius-sm); background: var(--db-surface-2); }
  .bellwrap { position: relative; }
  .bellmenu { background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); box-shadow: var(--db-shadow); position: absolute; top: calc(100% + 6px); right: 0; width: 250px; z-index: 30; padding: 4px; }
  .bellmenu .mh { padding: 4px 8px; }
  .bellmenu button { display: flex; flex-direction: column; width: 100%; padding: 6px 8px; border: 0; background: none; color: inherit; text-align: left; border-radius: var(--db-radius-sm); line-height: 1.3; }
  .bellmenu button:hover, .bellmenu button[aria-checked='true'] { background: var(--db-hover); }
  .bellmenu small { font-size: 0.75rem; }
  .linked { display: inline-flex; align-items: center; gap: 4px; font-size: 0.75rem; white-space: nowrap; }
</style>
