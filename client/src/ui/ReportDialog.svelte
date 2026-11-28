<script lang="ts">
  // Report a message to this server's moderators. Only they see it (with who reported); the writer
  // doesn't. Nothing leaves the server.
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Message } from '../lib/state/messages'
  import { REASONS } from '../lib/reports'
  let { server, m, onclose }: { server: ServerState; m: Message; onclose: () => void } = $props()
  let reason = $state('')
  let note = $state('')
  let err = $state('')
  let busy = $state(false)
  let sent = $state(false)
  async function send() {
    if (!reason || busy) return
    busy = true; err = ''
    try { await server.conn.request('report.create', { message_id: m.id, reason, note: note.trim() }); sent = true } catch (e: any) { err = e?.msg ?? 'Could not send the report.' }
    busy = false
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="dlg" role="dialog" aria-modal="true" aria-label="Report message">
  {#if sent}
    <h2>Thanks, the moderators will look at it</h2>
    <p class="faint">Only this server's moderators see your report. {server.authorName(m)} doesn't learn who reported. If someone is in danger right now, contact local emergency services too.</p>
    <div class="actions"><button class="btn primary" onclick={onclose}>Close</button></div>
  {:else}
    <h2>Report this message</h2>
    <blockquote class="quote"><b>{server.authorName(m)}</b> {m.body.slice(0, 280)}{m.body.length > 280 ? '…' : ''}</blockquote>
    <div class="reasons" role="radiogroup" aria-label="What's wrong">
      {#each REASONS as [id, label, hint] (id)}
        <label class="r" class:sel={reason === id}><input type="radio" name="reason" value={id} bind:group={reason} /><span><b>{label}</b><small class="faint">{hint}</small></span></label>
      {/each}
    </div>
    <label class="field"><span>Anything the moderators should know (optional)</span><textarea class="input" rows="2" maxlength="500" bind:value={note}></textarea></label>
    <p class="faint small">Goes to this server's moderators only. They see that you reported it; {server.authorName(m)} doesn't.</p>
    {#if err}<div class="error-text">{err}</div>{/if}
    <div class="actions"><button class="btn ghost" onclick={onclose}>Cancel</button><button class="btn primary" disabled={!reason || busy} onclick={send}>Send report</button></div>
  {/if}
</div>

<style>
  .scrim { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.5); z-index: 70; }
  .dlg { position: fixed; top: 50%; left: 50%; transform: translate(-50%, -50%); z-index: 71; width: min(480px, calc(100vw - 32px)); max-height: calc(100vh - 40px); overflow-y: auto;
    background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); box-shadow: var(--db-shadow); padding: 18px; display: grid; gap: 12px; }
  h2 { margin: 0; font: 600 1.125rem var(--db-font-display); }
  .quote { margin: 0; padding: 8px 10px; border-left: 2px solid var(--db-border); color: var(--db-text-2); font-size: 0.875rem; overflow-wrap: anywhere; }
  .reasons { display: grid; gap: 2px; }
  .r { display: flex; gap: 10px; align-items: flex-start; padding: 6px 8px; border-radius: var(--db-radius-sm); cursor: pointer; }
  .r:hover { background: var(--db-hover); }
  .r.sel { background: var(--db-surface-3); }
  .r input { margin-top: 3px; accent-color: var(--db-accent); }
  .r span { display: flex; flex-direction: column; }
  .r small { font-size: 0.75rem; }
  .field { display: grid; gap: 6px; }
  .field > span { font-size: 0.75rem; color: var(--db-text-3); font-weight: 700; }
  .small { font-size: 0.75rem; margin: 0; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; }
</style>
