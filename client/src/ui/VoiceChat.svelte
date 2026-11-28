<script lang="ts">
  // The voice channel's own text chat, beside the call: links and screenshots while you play,
  // without picking a text channel. Same messages, reactions and files as any channel.
  import { tick } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { voice } from '../lib/voice/voice.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import Avatar from './Avatar.svelte'
  import NameText from './NameText.svelte'
  import MessageItem from './MessageItem.svelte'
  import Composer from './Composer.svelte'
  import { fmtTime } from '../lib/time'

  let { server }: { server: ServerState } = $props()
  let chId = $derived(voice.channelId)
  let channel = $derived(server.channels.find((c) => c.id === chId))
  let list = $derived(server.messages[chId] ?? [])
  let replyTo = $state<Message | null>(null)
  let editing = $state<Message | null>(null)
  let scroller: HTMLDivElement | undefined = $state()
  $effect(() => { if (chId && !server.messages[chId]) server.loadHistory(chId).catch(() => {}) })
  $effect(() => { list.length; chId; server.markRead(chId); tick().then(() => scroller && (scroller.scrollTop = scroller.scrollHeight)) })
</script>

<aside class="vchat" aria-label="Voice channel chat">
  <header><Icon name="hash" size={16} /><b>Chat</b>{#if channel}<span class="faint">{channel.name}</span>{/if}<span class="grow"></span>
    <button class="icon-btn" title="Close chat" onclick={() => (app.panel = 'members')}><Icon name="x" size={16} /></button></header>
  {#if channel}
    <div class="scroll" bind:this={scroller}>
      {#if server.messages[chId] && !list.length}<p class="faint pad">Messages here are for everyone who can see {channel.name}. They stay after the call.</p>{/if}
      {#each list as m, i (m.nonce ?? m.id)}
        {@const prev = list[i - 1]}
        {@const cont = prev && prev.author === m.author && m.created_at - prev.created_at < 5 * 60_000 && !m.reply_to}
        <div class="one" class:cont>
          {#if !cont}<div class="meta"><Avatar {server} token={m.author} size={24} /><b><NameText {server} token={m.author} /></b><time class="faint">{fmtTime(m.created_at)}</time></div>{/if}
          <MessageItem {server} {m} inThread onreply={(x) => (replyTo = x)} onedit={(x) => (editing = x)} />
        </div>
      {/each}
    </div>
    <Composer {server} {channel} bind:replyTo bind:editing />
  {/if}
</aside>

<style>
  .vchat { width: 360px; flex: none; display: flex; flex-direction: column; background: var(--db-surface); border-left: 1px solid var(--db-border); min-height: 0; }
  header { height: 48px; flex: none; display: flex; align-items: center; gap: 8px; padding: 0 8px 0 14px; border-bottom: 1px solid var(--db-border); }
  .grow { flex: 1; }
  .scroll { flex: 1; overflow-y: auto; padding: 8px 0; min-height: 0; }
  .one { padding-top: 6px; }
  .one.cont { padding-top: 0; }
  .meta { display: flex; align-items: center; gap: 8px; padding: 0 12px 2px; font-size: 0.875rem; }
  .meta time { font-size: 0.75rem; }
  .one :global(.msg) { padding-left: 44px !important; padding-right: 12px; }
  .pad { padding: 12px; }
</style>
