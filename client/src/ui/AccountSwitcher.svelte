<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { onclose }: { onclose: () => void } = $props()
  let adding = $state(false)
  let label = $state('')

  async function pick(id: string) { await app.switchAccount(id); onclose() }
  async function add() { if (!label.trim()) return; await app.createAccount(label.trim()); onclose() }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); onclose() } }} />

<div class="pop menu-pop" role="dialog" aria-label="Switch account">
  <div class="title faint">Accounts on this device</div>
  {#each app.accounts as a (a.id)}
    <button class="acc" class:active={a.id === app.activeAccount?.id} onclick={() => pick(a.id)}>
      <span class="badge">{a.label.slice(0, 1).toUpperCase()}</span>
      <span class="lbl">{a.label}<small class="faint">{a.servers.length} server{a.servers.length === 1 ? '' : 's'}</small></span>
      {#if a.id === app.activeAccount?.id}<Icon name="check" size={16} />{/if}
    </button>
  {/each}
  {#if adding}
    <div class="row"><input class="input" bind:value={label} placeholder="New account label" onkeydown={(e) => e.key === 'Enter' && add()} />
      <button class="btn primary small" onclick={add}>Add</button></div>
  {:else}
    <button class="acc add" onclick={() => (adding = true)}><span class="badge"><Icon name="plus" size={16} /></span><span class="lbl">Add account</span></button>
  {/if}
</div>
<button class="scrim" aria-label="Close" onclick={onclose}></button>

<style>
  .pop { position: absolute; bottom: 56px; left: 8px; right: 8px; z-index: 20; background: var(--db-rail); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 8px; box-shadow: var(--db-shadow); }
  .scrim { position: fixed; inset: 0; z-index: 19; background: transparent; border: 0; cursor: default; }
  .title { font-size: 0.75rem; text-transform: uppercase; letter-spacing: 0.05em; padding: 4px 6px 8px; }
  .acc { display: flex; align-items: center; gap: 10px; width: 100%; border: 0; background: none; padding: 7px 6px; border-radius: 6px; text-align: left; }
  .acc:hover { background: var(--db-hover); }
  .acc.active { background: var(--db-active); }
  .badge { width: 30px; height: 30px; border-radius: 50%; display: grid; place-items: center; background: var(--db-surface-3); font-weight: 700; font-size: 0.8125rem; }
  .lbl { flex: 1; display: flex; flex-direction: column; line-height: 1.2; }
  .lbl small { font-size: 0.75rem; }
  .add { color: var(--db-text-2); }
  .row { display: flex; gap: 6px; padding: 4px; }
</style>
