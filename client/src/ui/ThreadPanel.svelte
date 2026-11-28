<script lang="ts">
  // A thread beside the chat: the message it started from, its replies, and a composer that posts
  // into the thread. Replies don't fill up the channel; the root shows "N replies".
  import { tick, untrack } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'
  import NameText from './NameText.svelte'
  import MessageItem from './MessageItem.svelte'
  import Composer from './Composer.svelte'
  import { fmtTime } from '../lib/time'

  let { server }: { server: ServerState } = $props()
  let t = $derived(app.thread && app.thread.host === server.hostPort ? app.thread : null)
  let channel = $derived(t ? server.channels.find((c) => c.id === t.channel) : undefined)
  let root = $derived(t ? server.messages[t.channel]?.find((m) => m.id === t.root) : undefined)
  let replies = $derived(t ? server.messages[-t.root] ?? [] : [])
  let replyTo = $state<Message | null>(null)
  let editing = $state<Message | null>(null)
  let scroller: HTMLDivElement | undefined = $state()
  let loadingOld = $state(false)
  // New replies scroll to the newest one. Only the reply count is tracked: clearing the search jump
  // marker must not re-run this (it scrolled away from the reply search had just shown).
  $effect(() => { replies.length; untrack(() => { if (!loadingOld && !app.threadJump) tick().then(() => scroller && (scroller.scrollTop = scroller.scrollHeight)) }) })
  async function older() {
    if (!t || !scroller) return
    loadingOld = true
    const h = scroller.scrollHeight
    await server.loadHistory(-t.root).catch(() => {})
    await tick()
    scroller.scrollTop += scroller.scrollHeight - h
    loadingOld = false
  }
  // From search: scroll to the reply and highlight it once (a soft fade, no blinking).
  $effect(() => {
    const id = app.threadJump
    if (!id || !replies.some((m) => m.id === id)) return
    tick().then(() => {
      const el = scroller?.querySelector(`[data-mid="${id}"]`) as HTMLElement | null
      if (!el) return
      el.scrollIntoView({ block: 'center' })
      el.classList.add('flash')
      setTimeout(() => el.classList.remove('flash'), 1600)
      app.threadJump = null
    })
  })
  function close() { app.thread = null; app.panel = 'members' }
</script>

<aside class="thread" aria-label="Thread">
  <header><Icon name="thread" size={16} /><b>Thread</b>{#if channel}<span class="faint">#{channel.name}</span>{/if}<span class="grow"></span>
    <button class="icon-btn" title="Close thread" onclick={close}><Icon name="x" size={16} /></button></header>
  {#if t && channel}
    <div class="scroll" bind:this={scroller}>
      {#if root}
        <div class="one">
          <div class="meta"><Avatar {server} token={root.author} size={28} /><b><NameText {server} token={root.author} /></b><time class="faint">{fmtTime(root.created_at)}</time></div>
          <MessageItem {server} m={root} inThread onreply={() => {}} onedit={() => {}} />
        </div>
      {:else if server.messages[t.channel] && !server.hasMore[t.channel]}<p class="faint pad">The message this thread started from was deleted.</p>
      {:else}<p class="faint pad">The first message is further up in the channel.</p>{/if}
      <div class="sep faint">{root?.thread?.count ?? replies.length} {(root?.thread?.count ?? replies.length) === 1 ? 'reply' : 'replies'}</div>
      {#if server.hasMore[-t.root]}<button class="btn small older" disabled={loadingOld} onclick={older}>{loadingOld ? 'Loading…' : 'Load earlier replies'}</button>{/if}
      {#each replies as m, i (m.nonce ?? m.id)}
        {@const prev = replies[i - 1]}
        <div class="one" class:cont={prev && prev.author === m.author && m.created_at - prev.created_at < 5 * 60_000}>
          {#if !(prev && prev.author === m.author && m.created_at - prev.created_at < 5 * 60_000)}
            <div class="meta"><Avatar {server} token={m.author} size={28} /><b><NameText {server} token={m.author} /></b><time class="faint">{fmtTime(m.created_at)}</time></div>
          {/if}
          <MessageItem {server} {m} inThread onreply={(x) => (replyTo = x)} onedit={(x) => (editing = x)} />
        </div>
      {/each}
    </div>
    <Composer {server} {channel} bind:replyTo bind:editing thread={t.root} />
  {/if}
</aside>

<style>
  .thread { width: 380px; flex: none; display: flex; flex-direction: column; background: var(--db-surface); border-left: 1px solid var(--db-border); min-height: 0; }
  header { height: 48px; flex: none; display: flex; align-items: center; gap: 8px; padding: 0 8px 0 14px; border-bottom: 1px solid var(--db-border); }
  .grow { flex: 1; }
  .scroll { flex: 1; overflow-y: auto; padding: 8px 0; min-height: 0; }
  .one { padding-top: 6px; }
  .one.cont { padding-top: 0; }
  .meta { display: flex; align-items: center; gap: 8px; padding: 0 12px 2px; font-size: 0.875rem; }
  .meta time { font-size: 0.75rem; }
  /* Message rows are indented for the channel's avatar column; the thread is narrower. */
  .one :global(.msg) { padding-left: 48px !important; padding-right: 12px; }
  .sep { display: flex; align-items: center; gap: 8px; margin: 10px 12px 4px; font-size: 0.75rem; }
  .sep::after { content: ''; flex: 1; height: 1px; background: var(--db-border); }
  .pad { padding: 12px; }
  .older { margin: 4px 12px; }
</style>
