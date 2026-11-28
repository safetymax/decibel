<script lang="ts">
  // Shown instead of the chat while a server can't be reached and nothing is loaded yet:
  // connecting = the moth slowly breathing; unreachable = asleep next to a dark lamp (Max's pick).
  // The connection keeps retrying by itself; "Try now" skips the wait.
  import type { ServerState } from '../lib/state/server.svelte'
  import { app } from '../lib/state/app.svelte'
  import Mascot from './Mascot.svelte'
  let { server }: { server: ServerState } = $props()
  let trying = $derived(server.status === 'connecting' || server.status === 'verifying' || server.status === 'joining')
  let name = $derived(server.server.name || server.hostPort)
</script>

<div class="asleep" class:trying>
  <div class="scene">
    {#if !trying}
      <svg class="lamp" viewBox="0 0 60 90" aria-hidden="true"><path d="M30 4v18" stroke="var(--db-text-3)" stroke-width="2" stroke-linecap="round"/><path d="M14 40 Q30 18 46 40 Z" fill="var(--db-surface-3)"/><circle cx="30" cy="44" r="7" fill="var(--db-surface-2)" stroke="var(--db-border)" stroke-width="2"/></svg>
    {/if}
    <span class="m"><Mascot pose={trying ? 'hello' : 'asleep'} size={130} /></span>
  </div>
  {#if trying}
    <h2>Reaching {name}…</h2>
    <p class="faint">This usually takes a second.</p>
  {:else}
    <h2>{name} is asleep</h2>
    <p class="faint">Decibel can't reach it right now. Maybe the computer it runs on is off or offline. We keep trying by ourselves.</p>
    {#if server.error}<p class="faint small">{server.error.msg ?? server.error.code}</p>{/if}
    <div class="acts"><button class="btn primary" onclick={() => server.conn.retryNow()}>Try now</button><button class="btn" onclick={() => (app.view = 'home')}>Go to Home</button></div>
  {/if}
</div>

<style>
  .asleep { flex: 1; display: grid; place-content: center; justify-items: center; text-align: center; gap: 6px; padding: 32px; }
  .scene { display: flex; align-items: flex-end; gap: 4px; min-height: 140px; }
  .lamp { width: 72px; height: 108px; margin-bottom: 20px; }
  h2 { margin: 8px 0 0; font: 600 1.3rem var(--db-font-display); }
  p { margin: 0; max-width: 46ch; }
  .small { font-size: 0.8125rem; }
  .acts { display: flex; gap: 8px; margin-top: 12px; }
  /* Connecting: the moth breathes slowly (never with Reduce motion). */
  .trying .m { animation: breathe 3.2s ease-in-out infinite; }
  @keyframes breathe { 0%, 100% { transform: scale(1); } 50% { transform: scale(1.04) translateY(-3px); } }
  :global([data-reduce-motion]) .trying .m { animation: none; }
</style>
