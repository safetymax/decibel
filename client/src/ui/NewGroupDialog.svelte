<script lang="ts">
  // Start a group DM with some of your friends (up to 10 people with you).
  import { app } from '../lib/state/app.svelte'
  import { MAX_GROUP, convOf } from '../lib/dm/dm.svelte'
  let { onclose }: { onclose: () => void } = $props()
  let dm = $derived(app.dm!)
  let name = $state('')
  let pick = $state<string[]>([])
  let busy = $state(false)
  let err = $state('')
  let friends = $derived(Object.values(dm.friends).filter((f) => f.state === 'friend').sort((a, b) => a.name.localeCompare(b.name)))
  async function create() {
    busy = true; err = ''
    try {
      const id = await dm.createGroup(name || pick.map((a) => dm.friends[a]?.name).join(', ').slice(0, 64), pick)
      app.homeView = { kind: 'dm', friend: convOf(id) }
      onclose()
    } catch (e: any) { err = e?.message ?? String(e) }
    busy = false
  }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); onclose() } }} />

<div class="overlay" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="modal" role="dialog" aria-modal="true" aria-label="New group">
    <h2>New group</h2>
    <p class="muted small">Pick friends to talk to together. They don't need to be friends with each other. Up to {MAX_GROUP} people, end-to-end encrypted.</p>
    <label class="field"><span>Name</span><input class="input" bind:value={name} maxlength="64" placeholder="e.g. Friday raid" /></label>
    {#if !friends.length}<p class="faint">Add some friends first (Home > Friends).</p>{/if}
    <div class="list">
      {#each friends as f (f.account)}
        <label class="check"><input type="checkbox" checked={pick.includes(f.account)} disabled={!pick.includes(f.account) && pick.length >= MAX_GROUP - 1}
          onchange={(e) => (pick = (e.target as HTMLInputElement).checked ? [...pick, f.account] : pick.filter((x) => x !== f.account))} /> <span>{f.name}</span></label>
      {/each}
    </div>
    {#if err}<p class="error-text">{err}</p>{/if}
    <div class="row">
      <button class="btn" onclick={onclose}>Cancel</button>
      <button class="btn primary" disabled={!pick.length || busy} onclick={create}>{busy ? 'Creating…' : `Create group (${pick.length + 1})`}</button>
    </div>
  </div>
</div>

<style>
  .modal { width: min(420px, 100%); display: grid; gap: 10px; padding: 20px; }
  h2 { margin: 0; }
  .small { font-size: 0.8125rem; margin: 0; }
  .list { display: grid; gap: 4px; max-height: 280px; overflow-y: auto; }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
</style>
