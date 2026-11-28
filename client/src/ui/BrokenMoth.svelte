<script lang="ts">
  // Error screen (Max's pick: the moth with a bandage). Shown by <svelte:boundary> when a part of the
  // app crashes: the rest keeps working, this part can be retried, and the details can be copied.
  import Mascot from './Mascot.svelte'
  let { error, reset }: { error: unknown; reset: () => void } = $props()
  let text = $derived(error instanceof Error ? `${error.name}: ${error.message}\n${error.stack ?? ''}` : String(error))
  let copied = $state(false)
  $effect(() => { console.error('Decibel caught an error:', error) })
</script>

<div class="broken" role="alert">
  <Mascot pose="hurt" size={120} />
  <h2>Something broke here</h2>
  <p class="faint">This part of Decibel hit a bug. The rest still works, and nothing was lost. Trying again usually helps.</p>
  <div class="acts">
    <button class="btn primary" onclick={reset}>Try again</button>
    <button class="btn" onclick={() => location.reload()}>Reload Decibel</button>
    <button class="btn ghost" onclick={async () => { try { await navigator.clipboard.writeText(text); copied = true } catch {} }}>{copied ? 'Copied' : 'Copy details for a bug report'}</button>
  </div>
</div>

<style>
  .broken { flex: 1; display: grid; place-content: center; justify-items: center; text-align: center; gap: 6px; padding: 32px; }
  h2 { margin: 8px 0 0; font: 600 1.3rem var(--db-font-display); }
  p { margin: 0; max-width: 46ch; }
  .acts { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; justify-content: center; }
</style>
