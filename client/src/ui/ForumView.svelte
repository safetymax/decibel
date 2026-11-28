<script lang="ts">
  // A forum channel: every post is a topic (first line = title) with its replies in a thread.
  // Posts are sorted by latest activity so living topics stay on top.
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { P } from '../lib/perm'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'
  import NameText from './NameText.svelte'

  let { server }: { server: ServerState } = $props()
  let chId = $derived(app.activeChannel[server.hostPort])
  let channel = $derived(server.channels.find((c) => c.id === chId))
  let posts = $derived([...(server.messages[chId] ?? [])].filter((m) => !m.poll).sort((a, b) => activity(b) - activity(a)))
  let canPost = $derived(server.can(P.SEND, chId))
  let writing = $state(false)
  let title = $state('')
  let body = $state('')
  let busy = $state(false)
  let err = $state('')
  let q = $state('')
  let shown = $derived(q.trim() ? posts.filter((m) => m.body.toLowerCase().includes(q.trim().toLowerCase())) : posts)
  $effect(() => { if (chId && server.status === 'ready' && !server.messages[chId]) server.loadHistory(chId).catch(() => {}) })
  $effect(() => { chId; server.markRead(chId); writing = false })

  const activity = (m: Message) => Math.max(m.created_at, m.thread?.last_at ?? 0)
  const titleOf = (m: Message) => m.body.split('\n')[0].slice(0, 140) || 'Untitled'
  const previewOf = (m: Message) => m.body.split('\n').slice(1).join(' ').replace(/<[@#][^>]+>/g, '').slice(0, 180)
  const ago = (t: number) => { const s = (Date.now() - t) / 1000; return s < 60 ? 'just now' : s < 3600 ? `${Math.floor(s / 60)} min ago` : s < 86400 ? `${Math.floor(s / 3600)} h ago` : new Date(t).toLocaleDateString() }
  async function post() {
    const t = title.trim().replace(/\n/g, ' ')
    if (!t || busy) return
    busy = true; err = ''
    try { await server.send(chId, body.trim() ? `${t}\n${body.trim()}` : t); title = ''; body = ''; writing = false }
    catch (e: any) { err = e?.msg ?? e?.message ?? 'Could not post.' }
    busy = false
  }
</script>

<header class="top">
  {#if channel}
    <span class="ic"><Icon name="forum" size={18} /></span><h1>{channel.name}</h1>
    {#if channel.topic}<span class="topic faint">{channel.topic}</span>{/if}
  {/if}
  <span class="grow"></span>
  <input class="input find" bind:value={q} placeholder="Find a post" aria-label="Find a post" />
  {#if canPost}<button class="btn small primary" onclick={() => (writing = !writing)}><Icon name="plus" size={14} /> New post</button>{/if}
</header>

<div class="scroll">
  {#if writing}
    <form class="card compose" onsubmit={(e) => { e.preventDefault(); post() }}>
      <input class="input" bind:value={title} maxlength="140" placeholder="Title: what is it about?" aria-label="Post title" />
      <textarea class="input" rows="4" bind:value={body} placeholder="Details (optional)" aria-label="Post text"></textarea>
      {#if err}<p class="error-text">{err}</p>{/if}
      <div class="row"><button type="button" class="btn small" onclick={() => (writing = false)}>Cancel</button><button class="btn small primary" disabled={!title.trim() || busy}>{busy ? 'Posting…' : 'Post'}</button></div>
    </form>
  {/if}
  {#if !server.messages[chId]}<p class="faint pad">Loading posts…</p>
  {:else if !posts.length}<div class="empty"><Icon name="forum" size={32} /><p>No posts yet.{#if canPost} Start one with <b>New post</b>: each post gets its own replies.{/if}</p></div>
  {:else if !shown.length}<p class="faint pad">No post matches "{q}".</p>{/if}
  {#each shown as m (m.nonce ?? m.id)}
    <button class="card post" class:open={app.panel === 'thread' && app.thread?.root === m.id} onclick={() => app.openThread(server, chId, m.id)}>
      <span class="ttl">{titleOf(m)}</span>
      {#if previewOf(m)}<span class="pv faint">{previewOf(m)}</span>{/if}
      <span class="meta">
        <Avatar {server} token={m.author} size={18} /><NameText {server} token={m.author} />
        <span class="faint">· {ago(m.created_at)}</span>
        <span class="grow"></span>
        <span class="rep"><Icon name="thread" size={14} /> {m.thread?.count ?? 0}</span>
        {#if m.thread?.last_at}<span class="faint">last reply {ago(m.thread.last_at)}</span>{/if}
      </span>
    </button>
  {/each}
  {#if server.hasMore[chId]}<button class="btn small more" onclick={() => server.loadHistory(chId)}>Load older posts</button>{/if}
</div>

<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 8px; padding: 0 12px 0 16px; border-bottom: 1px solid var(--db-border); color: var(--db-text-2); }
  .ic { display: grid; place-items: center; color: var(--db-text-3); }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0; color: var(--db-text); }
  .topic { font-size: 0.875rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding-left: 10px; border-left: 1px solid var(--db-border); }
  .grow { flex: 1; }
  .find { width: 180px; height: 30px; font-size: 0.875rem; }
  .scroll { flex: 1; overflow-y: auto; padding: 12px 16px; display: flex; flex-direction: column; gap: 8px; min-height: 0; }
  .card { display: flex; flex-direction: column; gap: 4px; padding: 12px 14px; border: 1px solid var(--db-border); border-radius: var(--db-radius); background: var(--db-surface); text-align: left; color: var(--db-text); }
  .post { cursor: pointer; }
  .post:hover, .post.open { border-color: var(--db-accent); }
  .ttl { font: 600 1rem var(--db-font-name); }
  .pv { font-size: 0.875rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .meta { display: flex; align-items: center; gap: 6px; font-size: 0.8125rem; margin-top: 2px; }
  .rep { display: inline-flex; align-items: center; gap: 4px; font-weight: 600; color: var(--db-text-2); }
  .compose { gap: 8px; }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
  .empty { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 40px 16px; color: var(--db-text-3); text-align: center; }
  .pad { padding: 8px 0; }
  .more { align-self: center; }
</style>
