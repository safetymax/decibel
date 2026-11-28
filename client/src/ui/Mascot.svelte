<script lang="ts">
  // The Decibel moth in an empty state. Which moth: Settings > Appearance > Mascot (auto = Rosie on
  // dark themes, Dusk on light ones; or none). Decorative only.
  import { app } from '../lib/state/app.svelte'
  import { pickMoth, mothSvg, isLight, seasonOf, type MothPose } from '../lib/mascot'
  let { pose, size = 96 }: { pose: MothPose; size?: number } = $props()
  let light = $derived(isLight(app.theme?.vars?.['--db-bg']))
  let id = $derived(pickMoth(app.settings.mascot, light))
</script>

{#if id}<span class="moth" aria-hidden="true">{@html mothSvg(id, pose, size, light, app.settings.mothSeasons ? seasonOf() : null)}</span>{/if}

<style>
  .moth { display: inline-flex; }
</style>
