<script lang="ts">
  // A file that could run code when opened (lib/filerisk). Shows who sent it and asks once before saving.
  import Icon from '../lib/icons/Icon.svelte'
  import { plainFileName } from '../lib/filerisk'

  let { name, size, from, onsave }: { name: string; size: string; from: string; /** '' = your own file */ onsave: () => void } = $props()
  let asking = $state(false)
</script>

<div class="prog" role="group" aria-label="Program file {plainFileName(name)}">
  <div class="row">
    <Icon name="shield-alert" size={22} />
    <span class="nm">{plainFileName(name)}<small class="faint">{size} · program file</small></span>
    {#if !asking}<button class="icon-btn" title="Save" aria-label="Save {plainFileName(name)}" onclick={() => (asking = true)}><Icon name="download" size={18} /></button>{/if}
  </div>
  <p class="why">Opening this runs it on your computer.{#if from} Only open it if you trust {from} and expected this file.{/if}</p>
  {#if asking}
    <div class="ask">
      <button class="btn small" onclick={() => { asking = false; onsave() }}>Save anyway</button>
      <button class="btn small ghost" onclick={() => (asking = false)}>Cancel</button>
    </div>
  {/if}
</div>

<style>
  .prog { display: flex; flex-direction: column; gap: 6px; margin-top: 4px; padding: 10px 12px; border-radius: var(--db-radius); background: var(--db-surface-2); border: 1px solid var(--db-warn); max-width: 420px; min-width: 240px; }
  .row { display: flex; align-items: center; gap: 10px; color: var(--db-warn); }
  .nm { flex: 1; display: flex; flex-direction: column; line-height: 1.2; color: var(--db-text); word-break: break-all; }
  .nm small { font-size: 0.75rem; }
  .why { margin: 0; font-size: 0.85rem; color: var(--db-text-2); }
  .ask { display: flex; gap: 8px; }
</style>
