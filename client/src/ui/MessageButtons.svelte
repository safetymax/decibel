<script lang="ts">
  // Buttons under a bot's message (e.g. the music bot's Pause / Skip). Pressing one only tells the bot
  // who pressed which button (msg.press); the bot decides what happens and usually edits the message.
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import Icon from '../lib/icons/Icon.svelte'

  let { server, m }: { server: ServerState; m: Message } = $props()
  let busy = $state('')
  let err = $state('')
  const ICONS = new Set(['play', 'pause', 'x', 'check', 'refresh', 'list', 'trash', 'speaker', 'speaker-off', 'heart', 'flag', 'bell', 'search', 'help'])

  async function press(id: string) {
    if (busy) return
    busy = id; err = ''
    try { await server.conn.request('msg.press', { message_id: m.id, button: id }) }
    catch (e: any) { err = e?.code === 'offline' ? 'The bot is offline right now.' : (e?.msg ?? 'That did not work.') }
    finally { setTimeout(() => (busy = ''), 400) }
  }
</script>

<div class="btns" data-testid="msg-buttons">
  {#each m.buttons ?? [] as b (b.id)}
    <button class="btn small {b.style ?? 'secondary'}" disabled={!!busy} aria-busy={busy === b.id} onclick={() => press(b.id)}>
      {#if b.icon && ICONS.has(b.icon)}<Icon name={b.icon} size={14} />{/if}{b.label}
    </button>
  {/each}
  {#if err}<span class="error-text small">{err}</span>{/if}
</div>

<style>
  .btns { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 6px; }
  .btn.primary { background: var(--db-accent); color: var(--db-accent-text); }
  .btn.danger { color: var(--db-danger); }
  .btn[aria-busy='true'] { opacity: 0.7; }
  .small { font-size: 0.75rem; }
</style>
