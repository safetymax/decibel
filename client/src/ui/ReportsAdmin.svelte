<script lang="ts">
  // Server settings > Reports: messages members flagged. One entry per message with every reason and
  // note; the text is a copy, so it stays readable after the message is removed.
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { P } from '../lib/perm'
  import { groupReports, isBanNotice, reasonLabel, OUTCOMES, type Report } from '../lib/reports'
  import { ago } from '../lib/mentionlist'
  import Avatar from './Avatar.svelte'

  let { server }: { server: ServerState } = $props()
  let showResolved = $state(false)
  let list = $state<Report[]>([])
  let err = $state('')
  let busy = $state(0)
  let groups = $derived(groupReports(list))

  async function load() {
    try {
      const r = await server.conn.request<{ reports: Report[]; open: number }>('reports.list', { resolved: showResolved })
      list = r.reports
      server.reportsOpen = r.open
    } catch (e: any) { err = e?.msg ?? String(e) }
  }
  $effect(() => { showResolved; server.reportsOpen; load() })

  const isMember = (t: string) => !!server.members[t]
  async function act(r: Report, outcome: string) {
    busy = r.message_id; err = ''
    try {
      if (outcome === 'removed') {
        if (!confirm('Remove this message for everyone?')) { busy = 0; return }
        await server.conn.request('msg.delete', { id: r.message_id }).catch((e: any) => { if (e?.code !== 'not_found') throw e })
      }
      if (outcome === 'banned') {
        if (!confirm(`Ban ${r.author_name || server.displayName(r.author)} here too?`)) { busy = 0; return }
        await server.conn.request('mod.ban', { token: r.author, reason: 'On a shared ban list: ' + r.body })
      }
      if (outcome === 'timed_out') await server.conn.request('mod.timeout', { token: r.author, seconds: 3600, reason: 'Reported: ' + reasonLabel(r.reason) })
      await server.conn.request('report.resolve', { message_id: r.message_id, outcome })
      await load()
    } catch (e: any) { err = e?.msg ?? String(e) }
    busy = 0
  }
  function goTo(r: Report) { app.openChannel(server, r.channel_id) }
  const channelName = (id: number) => server.channels.find((c) => c.id === id)?.name ?? 'deleted channel'
</script>

<h2>Reports</h2>
<p class="faint">Messages members reported to the moderators, and people that a followed ban list names. Only people who can manage messages see this. Who reported is shown here; the writer never learns it.</p>
<div class="seg" role="radiogroup" aria-label="Show">
  <button role="radio" aria-checked={!showResolved} class:on={!showResolved} onclick={() => (showResolved = false)}>Waiting{server.reportsOpen ? ` (${server.reportsOpen})` : ''}</button>
  <button role="radio" aria-checked={showResolved} class:on={showResolved} onclick={() => (showResolved = true)}>Handled</button>
</div>
{#if err}<p class="error-text">{err}</p>{/if}
{#if groups.length === 0}
  <p class="faint">{showResolved ? 'Nothing handled yet.' : 'Nothing waiting. Good.'}</p>
{:else}
  <ul class="reps">
    {#each groups as { first: r, reports } (r.message_id)}
      <li class="rep">
        <div class="head">
          {#if isMember(r.author)}<Avatar {server} token={r.author} size={28} />{/if}
          <span class="who"><b>{r.author_name || server.displayName(r.author)}</b><small class="faint">{#if isBanNotice(r)}joined or is a member · {ago(r.created_at)}{:else}in #{channelName(r.channel_id)} · reported {ago(r.created_at)}{/if}</small></span>
        </div>
        {#if isBanNotice(r)}
          <p class="body notice" data-testid="ban-notice">{r.body}<br /><small class="faint">{r.note}</small></p>
        {:else}
        <blockquote class="body">{r.body || '(no text, only files)'}</blockquote>
        <ul class="why">
          {#each reports as x (x.id)}
            <li><b>{reasonLabel(x.reason)}</b> <small class="faint">by {server.displayName(x.reporter)}</small>{#if x.note}<span class="note">“{x.note}”</span>{/if}</li>
          {/each}
        </ul>
        {/if}
        {#if r.resolved_at}
          <p class="faint small">{OUTCOMES[r.outcome ?? ''] ?? r.outcome} · {r.resolved_by ? server.displayName(r.resolved_by) : ''} · {ago(r.resolved_at)}{r.mod_note ? ` · “${r.mod_note}”` : ''}</p>
        {:else}
          <div class="acts">
            {#if isBanNotice(r)}
            <button class="btn small" disabled={busy === r.message_id} onclick={() => act(r, 'dismissed')}>Let them stay</button>
            {#if isMember(r.author) && server.can(P.TIMEOUT)}<button class="btn small danger" disabled={busy === r.message_id} onclick={() => act(r, 'timed_out')}>Time out for 1 hour</button>{/if}
            {#if server.can(P.BAN)}<button class="btn small danger" disabled={busy === r.message_id} onclick={() => act(r, 'banned')}>Ban here too</button>{/if}
            {:else}
            <button class="btn small" onclick={() => goTo(r)}>Go to the channel</button>
            <button class="btn small" disabled={busy === r.message_id} onclick={() => act(r, 'dismissed')}>Nothing wrong</button>
            <button class="btn small danger" disabled={busy === r.message_id} onclick={() => act(r, 'removed')}>Remove message</button>
            {#if isMember(r.author) && server.can(P.TIMEOUT)}<button class="btn small danger" disabled={busy === r.message_id} onclick={() => act(r, 'timed_out')}>Time out for 1 hour</button>{/if}
            {/if}
          </div>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .seg { display: inline-flex; background: var(--db-surface-2); border-radius: var(--db-radius); padding: 3px; gap: 2px; margin: 4px 0 10px; }
  .seg button { border: 0; background: none; padding: 5px 12px; border-radius: 6px; color: var(--db-text-2); font-size: 0.875rem; }
  .seg button.on { background: var(--db-surface-3); color: var(--db-text); }
  .reps { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--db-border); }
  .rep { padding: 12px 2px; border-bottom: 1px solid var(--db-border); display: grid; gap: 8px; }
  .head { display: flex; align-items: center; gap: 8px; }
  .who { display: flex; flex-direction: column; line-height: 1.25; }
  .who small { font-size: 0.75rem; }
  .body { margin: 0; padding: 6px 10px; border-left: 2px solid var(--db-danger); white-space: pre-wrap; overflow-wrap: anywhere; max-height: 10rem; overflow: auto; }
  .why { list-style: none; margin: 0; padding: 0; display: grid; gap: 2px; font-size: 0.875rem; }
  .note { color: var(--db-text-2); margin-left: 6px; }
  .acts { display: flex; flex-wrap: wrap; gap: 6px; }
  .small { font-size: 0.75rem; margin: 0; }
</style>
