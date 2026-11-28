<script lang="ts">
  import EmptyState from './EmptyState.svelte'
  // Home > Saved: messages you saved (bookmark in the message toolbar), from every server, newest
  // message first. Each server keeps your list for you (saved.list), so other devices see it too.
  import { untrack } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { previewText, ago } from '../lib/mentionlist'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'

  let rows = $state<{ s: ServerState; m: Message }[]>([])
  let loading = $state(false)
  let failed = $state<string[]>([])
  let ready = $derived(app.servers.filter((s) => s.status === 'ready'))

  async function load() {
    loading = true
    const fails: string[] = []
    const all = await Promise.all(ready.map(async (s) => {
      try { return (await s.loadSaved()).map((m) => ({ s, m })) } catch { fails.push(s.server.name); return [] }
    }))
    rows = all.flat().sort((a, b) => b.m.created_at - a.m.created_at)
    failed = fails; loading = false
  }
  let key = $derived(ready.map((s) => s.hostPort).join(','))
  $effect(() => { key; untrack(load) })

  function open(r: { s: ServerState; m: Message }) {
    if (r.m.thread_id) { app.openChannel(r.s, r.m.channel_id); app.openThread(r.s, r.m.channel_id, r.m.thread_id) }
    else app.openChannel(r.s, r.m.channel_id)
  }
  async function remove(r: { s: ServerState; m: Message }) {
    await r.s.toggleSaved(r.m.id, false)
    rows = rows.filter((x) => x !== r)
  }
</script>

<header class="top">
  <Icon name="bookmark" size={20} /><h1>Saved</h1>
  <span class="faint">Messages you saved with the bookmark in the message toolbar. Only you see this list.</span>
</header>
<div class="body" data-testid="saved-inbox">
  {#if failed.length}<p class="error-text">Couldn't ask {failed.join(', ')} (it may need an update).</p>{/if}
  {#if rows.length === 0 && !loading}<EmptyState icon="bookmark" text="Nothing saved yet. Point at a message and press the bookmark to keep it here." />{/if}
  <ul>
    {#each rows as r (r.s.hostPort + r.m.id)}
      {@const ch = r.s.channels.find((c) => c.id === r.m.channel_id)}
      <li>
        <button class="mrow" onclick={() => open(r)}>
          <Avatar server={r.s} token={r.m.author} size={32} />
          <span class="mbody">
            <span class="mhead"><b style:color={r.s.roleColor(r.m.author) || null}>{r.m.webhook || r.s.displayName(r.m.author)}</b> <small class="faint">in #{ch?.name ?? '?'}{r.m.thread_id ? ' (thread)' : ''} · {r.s.server.name} · {ago(r.m.created_at)}</small></span>
            <span class="mtext">{previewText(r.s, r.m)}</span>
          </span>
        </button>
        <button class="icon-btn rm" title="Remove from saved" onclick={() => remove(r)}><Icon name="x" size={16} /></button>
      </li>
    {/each}
  </ul>
  {#if loading}<p class="empty">Loading…</p>{/if}
</div>
<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 10px; padding: 0 16px; border-bottom: 1px solid var(--db-border); min-width: 0; }
  .top .faint { font-size: 0.8125rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0 8px 0 0; }
  .body { flex: 1; overflow-y: auto; padding: 18px 24px 40px; max-width: 760px; }
  ul { list-style: none; padding: 0; margin: 0 0 12px; display: grid; gap: 4px; }
  .empty { margin: 0; color: var(--db-text-3); font-size: 0.875rem; }
  .mrow { width: 100%; display: flex; gap: 10px; align-items: flex-start; border: 0; text-align: left; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-surface-2); color: var(--db-text); }
  .mrow:hover { filter: brightness(1.08); }
  .mbody { min-width: 0; flex: 1; display: flex; flex-direction: column; gap: 2px; }
  .mhead small { font-size: 0.75rem; }
  .mtext { color: var(--db-text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  li { display: flex; align-items: center; gap: 4px; }
  .rm { flex: none; }
</style>
