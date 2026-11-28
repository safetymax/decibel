<script lang="ts">
  // The people in a group DM: who is a friend, owner tools (add friends, remove, rename), leave.
  import { app } from '../lib/state/app.svelte'
  import type { Group } from '../lib/dm/dm.svelte'
  import { MAX_GROUP } from '../lib/dm/dm.svelte'
  import Icon from '../lib/icons/Icon.svelte'
  import FriendAvatar from './FriendAvatar.svelte'
  let { group, onclose }: { group: Group; onclose: () => void } = $props()
  let dm = $derived(app.dm!)
  let me = $derived(dm.token)
  let owner = $derived(group.owner === me)
  let adding = $state(false)
  let pick = $state<string[]>([])
  let rename = $state(group.name)
  let err = $state('')
  let addable = $derived(Object.values(dm.friends).filter((f) => f.state === 'friend' && !group.members.some((m) => m.account === f.account)))
  async function run(fn: () => Promise<unknown>) { err = ''; try { await fn() } catch (e: any) { err = e?.message ?? String(e) } }
</script>

<section class="members" aria-label="People in this group">
  {#if owner}
    <form class="row" onsubmit={(e) => { e.preventDefault(); run(() => dm.renameGroup(group.id, rename)) }}>
      <input class="input" bind:value={rename} maxlength="64" aria-label="Group name" />
      <button class="btn small" disabled={!rename.trim() || rename.trim() === group.name}>Rename</button>
    </form>
  {/if}
  <ul>
    {#each group.members as m (m.account)}
      {@const fr = dm.friends[m.account]}
      <li>
        <FriendAvatar account={m.account} name={m.name} size={28} />
        <span class="nm">{m.account === me ? 'You' : m.name}</span>
        {#if m.account === group.owner}<span class="tag">Owner</span>{/if}
        {#if m.account !== me && fr?.state === 'peer'}<span class="faint small" title="You can write to each other only inside this group">not a friend</span>{/if}
        {#if m.account !== me && !m.routes.length}<span class="faint small">joining…</span>{/if}
        <span class="grow"></span>
        {#if owner && m.account !== me}<button class="btn small" onclick={() => confirm(`Remove ${m.name} from the group?`) && run(() => dm.removeFromGroup(group.id, m.account))}>Remove</button>{/if}
      </li>
    {/each}
  </ul>
  {#if owner && group.members.length < MAX_GROUP}
    {#if adding}
      <div class="add">
        {#if !addable.length}<p class="faint small">All your friends are in this group already.</p>{/if}
        {#each addable as f (f.account)}<label class="check"><input type="checkbox" checked={pick.includes(f.account)} onchange={(e) => (pick = (e.target as HTMLInputElement).checked ? [...pick, f.account] : pick.filter((x) => x !== f.account))} /> <span>{f.name}</span></label>{/each}
        <div class="row"><button class="btn small primary" disabled={!pick.length} onclick={() => run(async () => { await dm.addToGroup(group.id, pick); pick = []; adding = false })}>Add</button><button class="btn small" onclick={() => (adding = false)}>Cancel</button></div>
      </div>
    {:else}<button class="btn small" onclick={() => (adding = true)}><Icon name="plus" size={14} /> Add friends</button>{/if}
  {/if}
  {#if err}<p class="error-text">{err}</p>{/if}
  <div class="row foot">
    <button class="btn small danger" onclick={() => confirm('Leave this group? Its messages are removed from this device.') && run(async () => { await dm.leaveGroup(group.id); app.homeView = { kind: 'overview' } })}>Leave group</button>
    <span class="grow"></span>
    <button class="btn small" onclick={onclose}>Close</button>
  </div>
</section>

<style>
  .members { padding: 10px 16px; border-bottom: 1px solid var(--db-border); background: var(--db-surface); display: grid; gap: 8px; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 4px; }
  li { display: flex; align-items: center; gap: 8px; }
  .nm { font: 600 0.875rem var(--db-font-name); }
  .tag { font-size: 0.6875rem; font-weight: 700; text-transform: uppercase; padding: 0 5px; border-radius: var(--db-radius-sm); background: var(--db-surface-3); }
  .grow { flex: 1; }
  .row { display: flex; gap: 8px; align-items: center; }
  .row .input { max-width: 280px; }
  .add { display: grid; gap: 4px; }
  .small { font-size: 0.75rem; }
</style>
