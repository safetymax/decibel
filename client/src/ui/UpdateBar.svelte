<script lang="ts">
  import { app } from '../lib/state/app.svelte'
  import { installUpdate, updateBar } from '../lib/update'
  import { openExternal } from '../lib/net/external'

  let bar = $derived(updateBar(app.update, app.updateLater, app.webUpdate))
  let busy = $state(false)
  let err = $state('')

  async function restart() {
    busy = true; err = ''
    try { await installUpdate() } catch (e: any) { err = String(e); busy = false }
  }
</script>

{#if bar}
  <div class="upd" role="status">
    <span class="txt">{bar.text}</span>
    {#if err}<span class="err">Update failed: {err}</span>{/if}
    {#if bar.action === 'restart'}
      <button class="btn small primary" disabled={busy} onclick={restart}>{busy ? 'Updating…' : 'Restart now'}</button>
    {:else if bar.action === 'reload'}
      <button class="btn small primary" onclick={() => location.reload()}>Reload</button>
    {:else if bar.action === 'download'}
      <button class="btn small primary" onclick={() => openExternal(bar.href)}>Download</button>
    {/if}
    <button class="btn small" disabled={busy} onclick={() => (app.updateLater = bar?.action === 'reload' ? 'web' : app.update?.version ?? null)}>Later</button>
  </div>
{/if}

<style>
  .upd { display: flex; align-items: center; gap: 8px; padding: 6px 12px; background: var(--db-surface); border-bottom: 1px solid var(--db-border); font-size: 0.875rem; }
  .txt { flex: 1; color: var(--db-text); }
  .err { color: var(--db-danger); font-size: 0.8125rem; }
</style>
