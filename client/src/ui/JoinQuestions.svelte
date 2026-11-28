<script lang="ts">
  // The welcome dialog for a server's join questions (lib/onboarding.ts). Shown once when someone first
  // opens a server that has questions, and again from the server menu. Skipping is always fine.
  import type { ServerState } from '../lib/state/server.svelte'
  import { togglePick, type Onboarding } from '../lib/onboarding'
  import Mascot from './Mascot.svelte'
  /** preview: the admin's look at it; nothing is sent. */
  let { server, ob, picks: start = [], onclose, preview = false }: { server: ServerState; ob: Onboarding; picks?: string[]; onclose: (answered: boolean) => void; preview?: boolean } = $props()
  let picks = $state<string[]>([...start])
  let busy = $state(false)
  let err = $state('')
  async function answer(list: string[]) {
    if (preview) { onclose(false); return }
    busy = true; err = ''
    try { await server.conn.request('onboarding.answer', { picks: list }); onclose(true) }
    catch (e: any) { err = e?.msg ?? String(e) }
    busy = false
  }
  const roleName = (id: string) => server.roles.find((r) => String(r.id) === id)?.name
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); onclose(false) } }} />

<div class="overlay" role="presentation">
  <div class="modal welcome" role="dialog" aria-label="Welcome to {server.server.name}">
    <header>
      <span class="moth"><Mascot pose="hello" size={56} /></span>
      <div><h2>Welcome to {server.server.name}</h2>
        <p class="muted">{ob.welcome || 'A few quick questions, so you see what fits you. You can change your answers any time in the server menu.'}</p></div>
    </header>
    <div class="body">
      {#each ob.questions as q (q.id)}
        <fieldset>
          <legend>{q.title} <small class="faint">{q.multi ? 'pick any' : 'pick one'}</small></legend>
          <div class="chips">
            {#each q.options as o (o.id)}
              <button type="button" class="chip" class:on={picks.includes(o.id)} aria-pressed={picks.includes(o.id)} onclick={() => (picks = togglePick(picks, q, o.id))}>
                {o.label}{#if o.role_id !== '0' && roleName(o.role_id)}<small class="faint">gives {roleName(o.role_id)}</small>{/if}
              </button>
            {/each}
          </div>
        </fieldset>
      {/each}
      {#if err}<p class="error-text">{err}</p>{/if}
    </div>
    <footer>
      <button class="btn ghost" disabled={busy} onclick={() => answer(start.length ? start : [])}>{start.length ? 'Keep my answers' : 'Skip for now'}</button>
      <button class="btn primary" disabled={busy} onclick={() => answer(picks)}>Done</button>
    </footer>
  </div>
</div>

<style>
  .welcome { max-width: 520px; }
  header { display: flex; gap: 14px; align-items: flex-start; }
  .moth { flex: none; }
  fieldset { border: 0; padding: 0; margin: 0 0 14px; }
  legend { font-weight: 600; margin-bottom: 8px; }
  legend small { font-weight: 400; margin-left: 6px; }
  .chips { display: flex; flex-wrap: wrap; gap: 8px; }
  .chip { display: inline-flex; flex-direction: column; align-items: flex-start; gap: 1px; padding: 7px 12px; border-radius: var(--db-radius); border: 1px solid var(--db-border); background: var(--db-surface-2); color: var(--db-text); cursor: pointer; text-align: left; }
  .chip small { font-size: 0.6875rem; }
  .chip:hover { border-color: var(--db-text-3); }
  .chip.on { border-color: var(--db-accent); background: var(--db-active); box-shadow: inset 0 0 0 1px var(--db-accent); }
</style>
