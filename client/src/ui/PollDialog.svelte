<script lang="ts">
  import { tick } from 'svelte'
  import type { ServerState, Channel } from '../lib/state/server.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { server, channel, onclose }: { server: ServerState; channel: Channel; onclose: () => void } = $props()
  let question = $state('')
  let options = $state(['', ''])
  let multi = $state(false)
  let hours = $state(24)
  let err = $state('')
  let busy = $state(false)
  let first: HTMLInputElement | undefined = $state()
  tick().then(() => first?.focus())
  let filled = $derived(options.map((o) => o.trim()).filter(Boolean))
  let ok = $derived(question.trim().length > 0 && filled.length >= 2)

  async function create() {
    if (!ok || busy) return
    busy = true; err = ''
    try {
      await server.conn.request('msg.send', { channel_id: channel.id, poll: { question: question.trim(), options: filled, multi, hours }, sig: server.signNew(channel.id, question.trim()) })
      onclose()
    } catch (e: any) { err = e.msg ?? e.code ?? 'Could not create the poll.' }
    busy = false
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="dlg" role="dialog" aria-modal="true" aria-label="Create a poll">
  <h2>Create a poll in #{channel.name}</h2>
  <label class="field"><span>Question</span><input class="input" bind:this={first} bind:value={question} maxlength="300" placeholder="What should we play tonight?" /></label>
  <div class="field"><span>Answers</span>
    {#each options as _, i}
      <div class="row">
        <input class="input" bind:value={options[i]} maxlength="100" placeholder={`Answer ${i + 1}`}
          onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); if (i === options.length - 1 && options.length < 10 && options[i].trim()) options = [...options, '']; else create() } }} />
        {#if options.length > 2}<button class="icon-btn" title="Remove answer" onclick={() => (options = options.filter((_, j) => j !== i))}><Icon name="x" size={14} /></button>{/if}
      </div>
    {/each}
    {#if options.length < 10}<button class="btn small ghost" onclick={() => (options = [...options, ''])}><Icon name="plus" size={14} /> Add an answer</button>{/if}
  </div>
  <label class="check"><input type="checkbox" bind:checked={multi} /> <span>People can pick more than one answer</span></label>
  <label class="field"><span>Open for</span>
    <select class="input" bind:value={hours}>
      <option value={1}>1 hour</option><option value={4}>4 hours</option><option value={24}>1 day</option><option value={72}>3 days</option><option value={168}>1 week</option><option value={0}>Until I close it</option>
    </select></label>
  {#if err}<div class="error-text">{err}</div>{/if}
  <div class="actions"><button class="btn ghost" onclick={onclose}>Cancel</button><button class="btn primary" disabled={!ok || busy} onclick={create}>Post poll</button></div>
</div>

<style>
  .scrim { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.5); z-index: 70; }
  .dlg { position: fixed; top: 50%; left: 50%; transform: translate(-50%, -50%); z-index: 71; width: min(460px, calc(100vw - 32px)); max-height: calc(100vh - 40px); overflow-y: auto;
    background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); box-shadow: var(--db-shadow); padding: 18px; display: grid; gap: 12px; }
  h2 { margin: 0; font: 600 1.125rem var(--db-font-display); }
  .field { display: grid; gap: 6px; }
  .field > span { font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.05em; color: var(--db-text-3); font-weight: 700; }
  .row { display: flex; gap: 6px; align-items: center; }
  .row .input { flex: 1; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; }
</style>
