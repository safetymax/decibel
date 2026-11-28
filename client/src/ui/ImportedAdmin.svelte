<script lang="ts">
  // Server settings > From Discord: messages moved over from Discord show their old name until you
  // say which member wrote them. Then they become that member's (their picture and profile), still
  // marked "from Discord". Undo puts them back.
  import type { ServerState } from '../lib/state/server.svelte'
  import Avatar from './Avatar.svelte'

  let { server, onwriters }: { server: ServerState; onwriters?: (n: number) => void } = $props()
  interface Writer { writer: string; name: string; origin: string; count: number; member?: string; last_at: number }
  let writers = $state<Writer[]>([])
  let pick = $state<Record<string, string>>({})
  let err = $state('')
  let busy = $state('')

  let members = $derived(Object.keys(server.members).filter((t) => !server.profiles[t]?.bot).sort((a, b) => server.displayName(a).localeCompare(server.displayName(b))))

  /** A likely match by name (same name, or one starts with the other), else nothing. */
  function guess(name: string) {
    const n = name.toLowerCase()
    return members.find((t) => server.displayName(t).toLowerCase() === n) ?? members.find((t) => { const d = server.displayName(t).toLowerCase(); return d.length > 2 && (d.startsWith(n) || n.startsWith(d)) }) ?? ''
  }

  async function load() {
    try {
      const r = await server.conn.request<{ writers: Writer[] }>('imported.writers')
      writers = r.writers
      for (const w of writers) if (!w.member && pick[w.writer] === undefined) pick[w.writer] = guess(w.name)
      onwriters?.(writers.length)
    } catch (e: any) { err = e?.msg ?? String(e) }
  }
  load()

  async function assign(w: Writer) {
    const m = pick[w.writer]
    if (!m) return
    busy = w.writer; err = ''
    try { await server.conn.request('imported.assign', { writer: w.writer, member: m }); await load() } catch (e: any) { err = e?.msg ?? String(e) }
    busy = ''
  }
  async function undo(w: Writer) {
    busy = w.writer; err = ''
    try { await server.conn.request('imported.unassign', { member: w.member, name: w.name }); await load() } catch (e: any) { err = e?.msg ?? String(e) }
    busy = ''
  }
  const where = (o: string) => (o === 'discord' ? 'Discord' : o)
</script>

<h2>Moved from Discord</h2>
<p class="faint">Old messages show the name their writer had on {where(writers[0]?.origin ?? 'discord')}. When that person has joined here, pick them: their old messages become theirs, with their picture and profile, and keep a small "from Discord" tag. You can undo it.</p>
{#if err}<p class="error-text">{err}</p>{/if}
{#if writers.length === 0}
  <p class="faint">No moved messages on this server.</p>
{:else}
  <ul class="ws">
    {#each writers as w (w.name + w.writer)}
      <li class="w">
        <span class="who"><b>{w.name}</b><small class="faint">{w.count} {w.count === 1 ? 'message' : 'messages'}</small></span>
        {#if w.member}
          <span class="now"><Avatar {server} token={w.member} size={24} /> is <b>{server.displayName(w.member)}</b></span>
          <button class="btn small" disabled={busy === w.writer} onclick={() => undo(w)}>Undo</button>
        {:else}
          <select class="input" aria-label="Who is {w.name} here" bind:value={pick[w.writer]}>
            <option value="">Not here yet</option>
            {#each members as t (t)}<option value={t}>{server.displayName(t)}</option>{/each}
          </select>
          <button class="btn small primary" disabled={!pick[w.writer] || busy === w.writer} onclick={() => assign(w)}>This is them</button>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .ws { list-style: none; margin: 12px 0 0; padding: 0; border-top: 1px solid var(--db-border); }
  .w { display: flex; align-items: center; gap: 12px; padding: 8px 2px; border-bottom: 1px solid var(--db-border); }
  .who { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .now { display: inline-flex; align-items: center; gap: 6px; color: var(--db-text-2); }
  select { max-width: 14rem; }
</style>
