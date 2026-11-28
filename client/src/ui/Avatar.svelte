<script lang="ts">
  // Avatar in the Decibel shape, with the member's decoration (a drawn frame; the old overlay pictures are ignored). Animated
  // pictures show their first frame when reduce motion is on; others' decorations follow the
  // "profile effects" switch. `url` / `deco` override the profile (studio previews).
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Decoration } from '../lib/state/profiles'
  import { isLight, mothSvg } from '../lib/mascot'
  let { server, token, size = 40, ring = false, url = undefined, deco = undefined }: { server: ServerState; token: string; size?: number; ring?: boolean; url?: string; deco?: Decoration | null } = $props()
  let p = $derived(server.profiles[token])
  let name = $derived(server.displayName(token))
  let online = $derived(server.online.includes(token))
  let still = $derived(app.settings.reduceMotion)
  let src = $derived(url ?? (p?.avatar ? server.fileUrl(p.avatar, still) : ''))
  let d = $derived(deco !== undefined ? deco : (app.settings.showEffects || token === server.token) ? p?.decoration ?? null : null)
  let c1 = $derived(d?.colors?.[0] ?? p?.accent ?? '#ff8f7e')
  let c2 = $derived(d?.colors?.[1] ?? c1)
  let bw = $derived(Math.max(2, Math.round(size / 18)))
</script>

<span class="av" class:ring class:pic={!!src} style:width="{size}px" style:height="{size}px" style:--accent={p?.accent ?? '#3a3d4a'} style:--ini={isLight(p?.accent ?? '#3a3d4a') ? 'rgba(20, 10, 10, 0.78)' : 'rgba(255, 250, 245, 0.92)'}>
  {#if src}
    <img src={src} alt="" width={size} height={size} />
  {:else}
    <span class="ini" style:font-size="{size * 0.4}px">{name.slice(0, 1).toUpperCase()}</span>
  {/if}
  {#if d?.style}
    <span class="deco {d.style}" class:spin={d.spin && !still} aria-hidden="true" style:--c1={c1} style:--c2={c2} style:--bw="{bw}px"></span>
  {/if}
  {#if d?.moth && size >= 20}
    <!-- The moth decoration sits on the top-right corner, about half the picture's size. -->
    <span class="deco-moth" aria-hidden="true" style:width="{Math.round(size * 0.72)}px" style:height="{Math.round(size * 0.72)}px">{@html mothSvg(d.moth, 'perched', Math.round(size * 0.72))}</span>
  {/if}
  {#if ring}{@const st = online ? server.statuses[token] ?? '' : ''}<span class="presence {st}" class:on={online} title={!online ? 'Offline' : st === 'dnd' ? 'Do not disturb' : st === 'idle' ? 'Away' : 'Online'}></span>{/if}
</span>

<style>
  @property --deco-a { syntax: '<angle>'; inherits: false; initial-value: 0deg; }
  .av { position: relative; flex: none; display: inline-grid; place-items: center; border-radius: var(--db-shape-avatar); background: var(--accent); }
  /* A picture sits on a neutral tile, so transparent pictures keep their outline (UX review P1, option C). */
  .av.pic { background: var(--db-surface-3); }
  img { width: 100%; height: 100%; border-radius: var(--db-shape-avatar); object-fit: cover; }
  .ini { font-family: var(--db-font-name); font-weight: 600; color: var(--ini); } /* dark or light per accent (UX review B7) */
  /* Readable at a glance (Max 2026-11-25: it was almost unreadable): at least 14 px with a thin cut-out ring. */
  .presence { position: absolute; right: -3px; bottom: -3px; width: max(14px, 42%); height: max(14px, 42%); max-width: 18px; max-height: 18px; box-sizing: border-box; border-radius: 50%; background: var(--db-text-3); border: 2.5px solid var(--db-surface); z-index: 2; }
  .presence.on { background: var(--db-ok); }
  /* Shapes too, not only colors: away = hollow, do not disturb = a bar. */
  .presence.on.idle { background: var(--db-surface); box-shadow: inset 0 0 0 3.5px var(--db-warn); }
  .presence.on.dnd { background: var(--db-danger) linear-gradient(var(--db-surface), var(--db-surface)) center / 60% 22% no-repeat; }
  /* Decoration: a frame just outside the avatar, drawn as a gradient ring (two colors) so it can turn slowly. */
  .deco { position: absolute; inset: calc(var(--bw) * -1.6); border-radius: var(--db-shape-avatar); pointer-events: none; z-index: 1;
    padding: var(--bw); background: conic-gradient(from var(--deco-a), var(--c1), var(--c2), var(--c1));
    -webkit-mask: linear-gradient(#000 0 0) content-box, linear-gradient(#000 0 0); -webkit-mask-composite: xor; mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0); }
  .deco.double { padding: calc(var(--bw) * 0.6); box-shadow: 0 0 0 calc(var(--bw) * 0.8) transparent, 0 0 0 calc(var(--bw) * 1.4) var(--c2); }
  .deco.glow { box-shadow: 0 0 calc(var(--bw) * 3) var(--c1); }
  .deco.dashed { background: none; padding: 0; -webkit-mask: none; mask: none; border: var(--bw) dashed var(--c1); }
  .deco.dots { background: none; padding: 0; -webkit-mask: none; mask: none; border: calc(var(--bw) * 1.2) dotted var(--c1); }
  .deco-moth { position: absolute; right: -26%; top: -30%; pointer-events: none; z-index: 2; display: inline-flex; }
  .deco.spin { animation: deco-turn 12s linear infinite; }
  @keyframes deco-turn { to { --deco-a: 360deg; } }
</style>
