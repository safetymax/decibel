<script lang="ts">
  // Speaking indicator around a profile picture. Style 'wave' (default, Max's pick): short bars around
  // the picture grow outward with the voice, eased so nothing blinks. Style 'ring' or reduced motion:
  // the steady ring. `level` (0..1) is used when known (your own mic); otherwise a gentle made-up
  // envelope runs while `speaking` is on.
  import type { Snippet } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import { ringBars, easeAmp, ringGeometry } from '../lib/voice/wavering'

  let { speaking, size, level, children }: { speaking: boolean; size: number; level?: number; children: Snippet } = $props()
  let wave = $derived((app.settings.speakingStyle ?? 'wave') === 'wave' && !app.settings.reduceMotion)
  let g = $derived(ringGeometry(size))
  let pad = $derived(Math.ceil(g.r0 + g.maxLen + g.stroke) - size / 2)
  let bars = $state<[number, number, number, number][]>([])

  let amp = 0
  let raf = 0
  let last = 0
  let t0 = Math.random() * 10 // people don't move in sync
  function frame(now: number) {
    const dt = last ? now - last : 16
    last = now
    const target = speaking ? (level ?? 0.55 + 0.25 * Math.abs(Math.sin(now / 430 + t0) * Math.sin(now / 710))) : 0
    amp = easeAmp(amp, target, dt)
    bars = ringBars(amp, now / 1000 + t0, g.n, g.r0, g.maxLen)
    if (speaking || amp > 0.01) raf = requestAnimationFrame(frame)
    else { raf = 0; last = 0; bars = [] }
  }
  $effect(() => {
    if (wave && speaking && !raf) raf = requestAnimationFrame(frame)
    return () => {}
  })
  $effect(() => () => { if (raf) cancelAnimationFrame(raf); raf = 0 })
</script>

<span class="sr" class:ring={!wave} class:on={speaking} style:--pad="{pad}px">
  {@render children()}
  {#if wave && bars.length}
    <svg class="bars" viewBox="{-size / 2 - pad} {-size / 2 - pad} {size + pad * 2} {size + pad * 2}" aria-hidden="true">
      <g stroke-width={g.stroke}>
        {#each bars as [x1, y1, x2, y2], i (i)}<line {x1} {y1} {x2} {y2} />{/each}
      </g>
    </svg>
  {/if}
</span>

<style>
  .sr { position: relative; display: inline-flex; flex: none; border-radius: var(--db-shape-avatar); }
  .bars { position: absolute; left: calc(var(--pad) * -1); top: calc(var(--pad) * -1); width: calc(100% + var(--pad) * 2); height: calc(100% + var(--pad) * 2); pointer-events: none; overflow: visible; }
  .bars line { stroke: var(--db-ok); stroke-linecap: round; }
  /* Steady ring (setting, or reduced motion): on while speaking, soft fade. */
  .sr.ring { box-shadow: 0 0 0 2px transparent; transition: box-shadow 160ms ease; }
  .sr.ring.on { box-shadow: 0 0 0 2px var(--db-ok); }
  :global([data-reduce-motion]) .sr.ring { transition: none; }
</style>
