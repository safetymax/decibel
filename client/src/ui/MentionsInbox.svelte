<script lang="ts">
  import EmptyState from './EmptyState.svelte'
  // Home > Mentions: every server's mentions of you (and replies to you, and @everyone/@here when
  // they count for you), read and unread, newest first. Each server answers for itself
  // (mentions.list); nothing is collected anywhere else.
  import { untrack } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { previewText, ago, mergeRows, type Row } from '../lib/mentionlist'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'

  let rows = $state<Row[]>([])
  let loading = $state(false)
  let failed = $state<string[]>([])
  /** Per server: the oldest id loaded and whether it has more. */
  let cursors = new Map<string, { before: number; more: boolean }>()
  let anyMore = $state(false)

  let ready = $derived(app.servers.filter((s) => s.status === 'ready'))

  async function load(first: boolean) {
    if (loading) return
    loading = true
    const fails: string[] = []
    const pages = await Promise.all(ready.map(async (s): Promise<Row[]> => {
      const c = cursors.get(s.hostPort)
      if (!first && c && !c.more) return []
      try {
        const r = await s.mentionsPage(first ? 0 : (c?.before ?? 0))
        const oldest = r.messages.reduce((n, m) => Math.min(n, m.id), Infinity)
        cursors.set(s.hostPort, { before: Number.isFinite(oldest) ? oldest : (c?.before ?? 0), more: r.more })
        return r.messages.map((m) => ({ s, m }))
      } catch {
        fails.push(s.server.name)
        cursors.set(s.hostPort, { before: 0, more: false })
        return []
      }
    }))
    rows = pages.reduce((acc, p) => mergeRows(acc, p), first ? [] : rows)
    anyMore = [...cursors.values()].some((c) => c.more)
    failed = fails
    loading = false
  }

  // Load when opened and when servers come online.
  let key = $derived(ready.map((s) => s.hostPort).join(','))
  $effect(() => { key; untrack(() => { cursors = new Map(); load(true) }) })

  const unread = (s: ServerState, id: number) => s.mentions.some((m) => m.id === id)

  function open(r: Row) {
    if (r.m.thread_id) { app.openChannel(r.s, r.m.channel_id); app.openThread(r.s, r.m.channel_id, r.m.thread_id) }
    else app.openChannel(r.s, r.m.channel_id)
  }
</script>

<header class="top">
  <Icon name="at" size={20} /><h1>Mentions</h1>
  <span class="faint">When someone writes your name, replies to you, or notifies everyone. Each server keeps its own; this list asks them all.</span>
</header>
<div class="body" data-testid="mentions-inbox">
  {#if failed.length}<p class="error-text">Couldn't ask {failed.join(', ')} (it may need an update).</p>{/if}
  {#if rows.length === 0 && !loading}
    <EmptyState moth="caughtup" text="No mentions yet. When someone writes your name or replies to you, it shows up here." />
  {/if}
  <ul>
    {#each rows as r (r.s.hostPort + r.m.id)}
      {@const ch = r.s.channels.find((c) => c.id === r.m.channel_id)}
      <li><button class="mrow" class:unread={unread(r.s, r.m.id)} onclick={() => open(r)}>
        <Avatar server={r.s} token={r.m.author} size={32} />
        <span class="mbody">
          <span class="mhead"><b style:color={r.s.roleColor(r.m.author) || null}>{r.m.webhook || r.s.displayName(r.m.author)}</b> <small class="faint">in #{ch?.name ?? '?'}{r.m.thread_id ? ' (thread)' : ''} · {r.s.server.name} · {ago(r.m.created_at)}</small></span>
          <span class="mtext">{previewText(r.s, r.m)}</span>
        </span>
        {#if unread(r.s, r.m.id)}<span class="dot" title="Unread"></span>{/if}
      </button></li>
    {/each}
  </ul>
  {#if loading}<p class="empty">Loading…</p>
  {:else if anyMore}<button class="btn small ghost" onclick={() => load(false)}>Load older mentions</button>{/if}
</div>

<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); min-width: 0; }
  .top .faint { font-size: 0.8125rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0 8px 0 0; }
  .body { flex: 1; overflow-y: auto; padding: 18px 24px 40px; max-width: 760px; }
  ul { list-style: none; padding: 0; margin: 0 0 12px; display: grid; gap: 4px; }
  .empty { margin: 0; color: var(--db-text-3); font-size: 0.875rem; }
  .mrow { width: 100%; display: flex; gap: 10px; align-items: flex-start; border: 0; text-align: left; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-surface-2); color: var(--db-text); }
  .mrow.unread { background: var(--db-mention); box-shadow: inset 3px 0 var(--db-highlight); }
  .mrow:hover { filter: brightness(1.08); }
  .mbody { min-width: 0; flex: 1; display: flex; flex-direction: column; gap: 2px; }
  .mhead small { font-size: 0.75rem; }
  .mtext { color: var(--db-text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--db-highlight); flex: none; margin-top: 6px; }
</style>
