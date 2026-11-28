<script lang="ts">
  // A bot's pinned card in the voice room (the music bot's "Now playing" with Pause / Skip / Stop).
  // The card is the bot's own message in this room's chat; the bot edits it as the music changes.
  import type { ServerState } from '../lib/state/server.svelte'
  import { parseMarkdown } from '../lib/markdown'
  import Markdown from './Markdown.svelte'
  import MessageButtons from './MessageButtons.svelte'
  import Avatar from './Avatar.svelte'
  import NameText from './NameText.svelte'

  let { server, channelId, bot, id }: { server: ServerState; channelId: number; bot: string; id: number } = $props()
  let m = $derived((server.messages[channelId] ?? []).find((x) => x.id === id))
  $effect(() => { if (!m) server.loadUntil(channelId, id, 5).catch(() => {}) })
  let nodes = $derived(m ? parseMarkdown(m.body, {}) : [])
</script>

{#if m}
  <div class="card" data-testid="voice-card">
    <Avatar {server} token={bot} size={32} />
    <div class="txt">
      <div class="who"><NameText {server} token={bot} /></div>
      <Markdown {nodes} {server} />
      {#if m.buttons?.length}<MessageButtons {server} {m} />{/if}
    </div>
  </div>
{/if}

<style>
  .card { display: flex; gap: 10px; align-items: flex-start; margin: 10px 14px 0; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-surface); border: 1px solid var(--db-border); }
  .txt { min-width: 0; font-size: 0.875rem; color: var(--db-text); }
  .who { font: 600 0.75rem var(--db-font-name); color: var(--db-text-2); margin-bottom: 2px; }
</style>
