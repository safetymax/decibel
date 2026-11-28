<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { voice } from '../lib/voice/voice.svelte'
  import { P } from '../lib/perm'
  import { fromLocalInput, isLive, relative, toLocalInput, when } from '../lib/events'
  import { hour12 } from '../lib/time'
  import Icon from '../lib/icons/Icon.svelte'

  let { server, onclose }: { server: ServerState; onclose: () => void } = $props()
  let now = $state(Date.now())
  $effect(() => { const t = setInterval(() => (now = Date.now()), 30_000); return () => clearInterval(t) })
  let creating = $state(false)
  let title = $state(''), description = $state('')
  let startsAt = $state(toLocalInput(Math.ceil((Date.now() + 3600_000) / 1800_000) * 1800_000))
  let duration = $state(2)
  let channelId = $state<number | null>(null)
  let err = $state(''), busy = $state(false)
  let canCreate = $derived(server.can(P.CREATE_EVENTS))
  let places = $derived(server.channels.filter((c) => c.kind !== 'category'))

  async function create() {
    err = ''; busy = true
    const s = fromLocalInput(startsAt)
    try {
      await server.conn.request('event.create', { title, description, starts_at: s, ends_at: duration ? s + duration * 3600_000 : 0, channel_id: channelId })
      creating = false; title = ''; description = ''
    } catch (e: any) { err = e.msg ?? e.code }
    busy = false
  }
  async function rsvp(id: number, going: boolean) {
    try { await server.conn.request('event.rsvp', { id, going }) } catch (e: any) { err = e.msg ?? e.code }
  }
  async function remove(id: number) {
    if (!confirm('Remove this event for everyone?')) return
    try { await server.conn.request('event.delete', { id }) } catch (e: any) { err = e.msg ?? e.code }
  }
  const chName = (id: number | null) => server.channels.find((c) => c.id === id)
  const names = (toks: string[]) => toks.slice(0, 8).map((t) => server.displayName(t)).join(', ') + (toks.length > 8 ? ` +${toks.length - 8}` : '')
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="dlg" role="dialog" aria-modal="true" aria-label="Events">
  <header><h2>Events on {server.server.name}</h2><button class="icon-btn" title="Close" onclick={onclose}><Icon name="x" /></button></header>
  {#if creating}
    <div class="form">
      <label class="field"><span>What</span><input class="input" bind:value={title} maxlength="100" placeholder="Gaming night" /></label>
      <div class="two">
        <label class="field"><span>Starts</span><input class="input" type="datetime-local" bind:value={startsAt} /></label>
        <label class="field"><span>Lasts</span><select class="input" bind:value={duration}>
          <option value={1}>1 hour</option><option value={2}>2 hours</option><option value={3}>3 hours</option><option value={5}>5 hours</option><option value={0}>Open end</option></select></label>
      </div>
      <label class="field"><span>Where (optional)</span><select class="input" bind:value={channelId}>
        <option value={null}>No channel</option>{#each places as c}<option value={c.id}>{c.kind === 'voice' ? c.name + ' (voice)' : '#' + c.name}</option>{/each}</select></label>
      <label class="field"><span>Details (optional)</span><textarea class="input" rows="3" bind:value={description} maxlength="1000"></textarea></label>
      {#if err}<div class="error-text">{err}</div>{/if}
      <div class="actions"><button class="btn ghost" onclick={() => (creating = false)}>Cancel</button><button class="btn primary" disabled={!title.trim() || busy} onclick={create}>Plan it</button></div>
    </div>
  {:else}
    {#if canCreate}<button class="btn primary new" onclick={() => (creating = true)}><Icon name="plus" size={16} /> Plan an event</button>{/if}
    {#if err}<div class="error-text">{err}</div>{/if}
    <ul class="list">
      {#each server.events as e (e.id)}
        {@const going = e.going.includes(server.token)}
        {@const ch = chName(e.channel_id)}
        <li class:live={isLive(e, now)}>
          <div class="when"><b>{when(e.starts_at, now, undefined, hour12())}</b><span class="faint">{relative(e, now)}</span></div>
          <div class="body">
            <div class="t">{e.title}</div>
            {#if ch}<div class="faint small"><Icon name={ch.kind === 'voice' ? 'speaker' : 'hash'} size={12} /> {ch.name}</div>{/if}
            {#if e.description}<p class="desc">{e.description}</p>{/if}
            <div class="faint small">{e.going.length} going{#if e.going.length}: {names(e.going)}{/if} · planned by {server.displayName(e.creator)}</div>
          </div>
          <div class="acts">
            <button class="btn small" class:primary={!going} onclick={() => rsvp(e.id, !going)}>{going ? 'Not going' : "I'm going"}</button>
            {#if ch?.kind === 'voice' && isLive(e, now)}<button class="btn small" onclick={() => { voice.join(server, ch.id); onclose() }}>Join voice</button>
            {:else if ch && ch.kind === 'text'}<button class="btn small ghost" onclick={() => { app.openChannel(server, ch.id); onclose() }}>Open #{ch.name}</button>{/if}
            {#if e.creator === server.token || server.can(P.MANAGE_SERVER)}<button class="icon-btn" title="Remove event" onclick={() => remove(e.id)}><Icon name="trash" size={15} /></button>{/if}
          </div>
        </li>
      {:else}
        <li class="none faint">Nothing planned yet.{canCreate ? ' Plan the next game night!' : ''}</li>
      {/each}
    </ul>
    <p class="faint small">If you're going, Decibel reminds you 10 minutes before it starts.</p>
  {/if}
</div>

<style>
  .scrim { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.5); z-index: 70; }
  .dlg { position: fixed; top: 50%; left: 50%; transform: translate(-50%, -50%); z-index: 71; width: min(600px, calc(100vw - 32px)); max-height: calc(100vh - 40px); overflow-y: auto;
    background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); box-shadow: var(--db-shadow); padding: 18px; display: grid; gap: 12px; }
  header { display: flex; justify-content: space-between; align-items: center; }
  h2 { margin: 0; font: 600 1.125rem var(--db-font-display); }
  .new { justify-self: start; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
  .list li { display: grid; grid-template-columns: 130px 1fr auto; gap: 12px; padding: 12px; border-radius: var(--db-radius); background: var(--db-surface-2); border: 1px solid var(--db-border); }
  .list li.live { border-color: var(--db-ok); }
  .list li.none { display: block; }
  .when { display: flex; flex-direction: column; font-size: 0.8125rem; }
  .live .when span { color: var(--db-ok); font-weight: 700; }
  .t { font-weight: 700; }
  .desc { margin: 4px 0; white-space: pre-wrap; font-size: 0.8438rem; }
  .small { font-size: 0.75rem; }
  .acts { display: flex; flex-direction: column; gap: 6px; align-items: flex-end; }
  .form { display: grid; gap: 10px; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .field { display: grid; gap: 6px; }
  .field > span { font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.05em; color: var(--db-text-3); font-weight: 700; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; }
  @media (max-width: 560px) { .list li { grid-template-columns: 1fr; } .acts { align-items: flex-start; flex-direction: row; } }
</style>
