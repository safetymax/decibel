<script lang="ts">
  // Full Poster lockup: oversized italic "decibel" (about 70%) with the waving Rosie (about 30%), tilted −5°,
  // Rosie a further 15°, hand toward the word. Decorative: the view carries the real heading and the name
  // is read from that. With Mascot Off the Signal D mark sits on a plum tile instead of Rosie.
  import { app } from '../lib/state/app.svelte'
  import Mascot from './Mascot.svelte'
  import Mark from '../lib/icons/Mark.svelte'
  let { testid }: { testid?: string } = $props()
</script>

<div class="lockup-box" aria-hidden="true">
  <div class="lockup">
    <span class="word">decibel</span>
    <span class="art" class:off={app.settings.mascot === 'off'} data-testid={testid}>
      {#if app.settings.mascot === 'off'}<span class="tile"><Mark size={64} /></span>{:else}<Mascot pose="hello" size={160} />{/if}
    </span>
  </div>
</div>

<style>
  /* The unrotated parent reserves the overhang (ascenders, descenders, the tilt). */
  .lockup-box { container-type: inline-size; width: 100%; padding-block: 3cqi 2cqi; pointer-events: none; user-select: none; }
  .lockup { display: grid; grid-template-columns: 70% 30%; align-items: center; transform: rotate(-5deg); transform-origin: 40% 50%; }
  .word {
    font-family: var(--db-font-display); font-style: italic; font-weight: 850; font-synthesis: none;
    font-variation-settings: 'opsz' 144, 'SOFT' 90, 'WONK' 1;
    font-size: 23cqi; line-height: 0.98; letter-spacing: -0.07em;
    padding: 0.04em 0.1em 0.12em 0.02em; /* room for the i dot, the descender-free baseline and the final l */
    color: var(--db-poster-ink, #29162a); white-space: nowrap;
  }
  .art { justify-self: center; width: 100%; max-width: 30cqi; display: grid; place-items: center; transform: rotate(15deg); }
  .art :global(svg) { width: 100%; height: auto; display: block; }
  .art :global(.moth) { width: 100%; }
  /* The mark is never rotated: cancel the parent tilt so the tile sits upright. */
  .art.off { transform: none; }
  .tile { transform: rotate(5deg); display: grid; place-items: center; width: 62%; aspect-ratio: 1; border-radius: 22px 22px 22px 7px; background: var(--db-poster-ink, #29162a); }
  .tile :global(svg) { width: 70%; height: auto; }
</style>
