<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import { hour12 } from '../lib/time'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'

  /** Search results or pinned messages for the open server (right side of chat). */
  let { server, mode }: { server: ServerState; mode: 'search' | 'pins' } = $props()
  let chId = $derived(app.activeChannel[server.hostPort])
  let scope = $state<'channel' | 'all'>('all')
  let author = $state('')
  let has = $state<'' | 'file' | 'link'>('')
  let results = $state<Message[]>([])
  let more = $state(false)
  let busy = $state(false)
  let err = $state('')
  let ran = $state(false)

  let members = $derived(Object.keys(server.members).map((t) => ({ t, n: server.displayName(t) })).sort((a, b) => a.n.localeCompare(b.n)))

  async function run(append = false) {
    err = ''
    if (mode === 'pins') {
      busy = true
      try { results = (await server.conn.request<{ messages: Message[] }>('pin.list', { channel_id: chId })).messages } catch (e: any) { err = e?.msg ?? 'Could not load pins.' }
      busy = false
      ran = true
      return
    }
    if (!app.searchText.trim() && !author && !has) { results = []; ran = false; return }
    busy = true
    try {
      const r = await server.conn.request<{ messages: Message[]; more: boolean }>('msg.search', {
        query: app.searchText, channel_id: scope === 'channel' ? chId : 0, author, has,
        before_id: append && results.length ? results[results.length - 1].id : 0,
      })
      results = append ? [...results, ...r.messages] : r.messages
      more = r.more
    } catch (e: any) { err = e?.msg ?? 'Search failed.' }
    busy = false
    ran = true
  }

  // Re-run when the query, filters, channel or mode change.
  $effect(() => { app.searchText; scope; author; has; chId; mode; run() })
  // Pins change live (msg.edited carries the pinned flag): refresh the list.
  $effect(() => {
    if (mode !== 'pins') return
    return server.conn.on('msg.edited', ({ message }) => { if (message.channel_id === chId) run() })
  })

  const chName = (id: number) => server.channels.find((c) => c.id === id)?.name ?? '?'
  const when = (t: number) => new Date(t).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short', hour12: hour12() })
  function text(m: Message) {
    const t = m.body.replace(/<@(db1-[a-z2-7]{52})>/g, (_, tok) => '@' + server.displayName(tok)).replace(/<#(\d{1,15})>/g, (_: string, id: string) => '#' + (server.channels.find((c) => c.id === Number(id))?.name ?? 'deleted-channel')).replace(/<@(everyone|here)>/g, '@$1').replace(/\|\|(.+?)\|\|/g, '(spoiler)')
    return t.length > 280 ? t.slice(0, 280) + '…' : t || (m.attachments.length ? `${m.attachments.length} file${m.attachments.length > 1 ? 's' : ''}` : '')
  }
  /** Highlight the searched words (plain text, no HTML). */
  function parts(t: string): { s: string; hit: boolean }[] {
    const words = app.searchText.trim().split(/\s+/).filter((w) => w.length > 1).map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
    if (!words.length || mode !== 'search') return [{ s: t, hit: false }]
    const re = new RegExp(`(${words.join('|')})`, 'gi')
    return t.split(re).map((s, i) => ({ s, hit: i % 2 === 1 }))
  }
</script>

<aside class="panel" aria-label={mode === 'search' ? 'Search results' : 'Pinned messages'}>
  <header>
    <b>{mode === 'search' ? 'Search' : `Pinned in #${chName(chId)}`}</b>
    <button class="icon-btn" title="Close" onclick={() => (app.panel = 'members')}><Icon name="x" size={16} /></button>
  </header>
  {#if mode === 'search'}
    <div class="filters">
      <div class="seg">
        <button class:on={scope === 'all'} onclick={() => (scope = 'all')}>All channels</button>
        <button class:on={scope === 'channel'} onclick={() => (scope = 'channel')}>#{chName(chId)}</button>
      </div>
      <div class="row">
        <select class="input small" bind:value={author} aria-label="From"><option value="">From anyone</option>{#each members as m (m.t)}<option value={m.t}>{m.n}</option>{/each}</select>
        <select class="input small" bind:value={has} aria-label="Contains"><option value="">Any message</option><option value="file">With files</option><option value="link">With links</option></select>
      </div>
    </div>
  {/if}
  <div class="list">
    {#if err}<p class="error-text pad">{err}</p>{/if}
    {#if busy && !results.length}<p class="faint pad">Searching…</p>{/if}
    {#if ran && !busy && !results.length && !err}
      <p class="faint pad">{mode === 'pins' ? 'Nothing is pinned here yet. People who can manage messages pin them with the pin button on a message.' : 'No messages found.'}</p>
    {/if}
    {#if !ran && mode === 'search'}<p class="faint pad">Type in the search box above the chat and press Enter. Only channels you can see are searched.</p>{/if}
    {#each results as m (m.id)}
      <button class="res" onclick={() => app.jumpTo(server, m.channel_id, m.id, m.thread_id)}>
        <span class="rh"><Avatar {server} token={m.author} size={22} /><b style:color={server.roleColor(m.author) || null}>{server.authorName(m)}</b>
          <small class="faint">{mode === 'search' ? `#${chName(m.channel_id)} · ` : ''}{when(m.created_at)}</small></span>
        <span class="rt">{#each parts(text(m)) as p}{#if p.hit}<mark>{p.s}</mark>{:else}{p.s}{/if}{/each}</span>
      </button>
    {/each}
    {#if more && mode === 'search'}<button class="btn small more" disabled={busy} onclick={() => run(true)}>Show older results</button>{/if}
  </div>
</aside>

<style>
  .panel { width: 340px; flex: none; background: var(--db-surface); display: flex; flex-direction: column; min-height: 0; border-left: 1px solid var(--db-border); }
  header { height: 48px; flex: none; display: flex; align-items: center; justify-content: space-between; padding: 0 8px 0 14px; border-bottom: 1px solid var(--db-border); }
  header b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .filters { padding: 10px 10px 4px; display: grid; gap: 6px; }
  .seg { display: flex; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 3px; gap: 2px; }
  .seg button { flex: 1; border: 0; background: none; padding: 4px 8px; border-radius: 6px; color: var(--db-text-2); font-size: 0.8125rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .seg button.on { background: var(--db-surface-3); color: var(--db-text); font-weight: 600; }
  .row { display: flex; gap: 6px; }
  .row select { flex: 1; min-width: 0; font-size: 0.8125rem; padding: 4px 6px; }
  .list { flex: 1; overflow-y: auto; padding: 6px; display: flex; flex-direction: column; gap: 4px; }
  .pad { padding: 8px; margin: 0; font-size: 0.8125rem; }
  .res { display: flex; flex-direction: column; gap: 4px; text-align: left; border: 0; background: var(--db-bg); border-radius: var(--db-radius); padding: 8px 10px; color: var(--db-text); }
  .res:hover { background: var(--db-hover); outline: 1px solid var(--db-border); }
  .rh { display: flex; align-items: center; gap: 6px; font-size: 0.8125rem; }
  .rh small { font-size: 0.7188rem; margin-left: auto; white-space: nowrap; }
  .rt { font-size: 0.875rem; color: var(--db-text-2); overflow-wrap: anywhere; white-space: pre-wrap; }
  mark { background: var(--db-mention); color: var(--db-text); border-radius: 3px; padding: 0 1px; box-shadow: inset 0 -1px var(--db-highlight); }
  .more { align-self: center; margin: 6px 0; }
</style>
