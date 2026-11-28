<script lang="ts">
  // Art behind a member's name in lists (their nameplate): a gradient or a picture, faded so the
  // name stays readable. Others' nameplates follow the "name styles" switch. `plate` overrides (previews).
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Nameplate } from '../lib/state/profiles'
  let { server, token, plate = undefined, imageUrl = undefined }: { server: ServerState; token: string; plate?: Nameplate | null; imageUrl?: string } = $props()
  let n = $derived(plate !== undefined ? plate : (app.settings.showNameStyles !== false || token === server.token) ? server.profiles[token]?.nameplate ?? null : null)
  let bg = $derived.by(() => {
    if (!n) return ''
    if (n.image) return `url("${imageUrl ?? server.fileUrl(n.image, app.settings.reduceMotion)}") center / cover`
    return n.colors && n.colors.length >= 2 ? `linear-gradient(${n.angle ?? 90}deg, ${n.colors.join(', ')})` : ''
  })
</script>

{#if bg}<span class="plate" aria-hidden="true" style:background={bg} style:opacity={(n?.opacity || 600) / 1000}></span>{/if}

<style>
  /* Fades out to the right so text on the plate stays readable. */
  .plate { position: absolute; inset: 0; border-radius: inherit; pointer-events: none; z-index: 0;
    -webkit-mask: linear-gradient(90deg, #000 0%, #000 45%, transparent 100%); mask: linear-gradient(90deg, #000 0%, #000 45%, transparent 100%); }
</style>
