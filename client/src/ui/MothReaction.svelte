<script lang="ts">
  // A built-in moth reaction (":moth-hi:" ...), drawn in the viewer's own moth design (lib/mothreact.ts).
  import { app } from '../lib/state/app.svelte'
  import { isLight } from '../lib/mascot'
  import { mothReactionSvg, mothReactionLabel } from '../lib/mothreact'
  let { e, size = 24 }: { e: string; size?: number } = $props()
  let light = $derived(isLight(app.theme?.vars?.['--db-bg']))
  let svg = $derived(mothReactionSvg(e, size, app.settings.mascot, light))
</script>

{#if svg}<span class="mr" role="img" aria-label={`Moth: ${mothReactionLabel(e)}`}>{@html svg}</span>{/if}

<style>
  .mr { display: inline-flex; line-height: 0; margin: -3px -2px; }
  .mr :global(svg) { overflow: visible; }
</style>
