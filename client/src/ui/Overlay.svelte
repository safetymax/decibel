<script lang="ts">
  // The voice overlay window's page (desktop, ?overlay=1): who is in my voice channel and who speaks.
  // It gets its state from the main window (lib/desktop/overlay.svelte.ts); it never connects anywhere.
  import { onMount } from 'svelte'
  type Person = { name: string; initial: string; color: string; speaking: boolean; muted: boolean; deafened: boolean; me: boolean; net?: string }
  let st = $state<{ channel: string; people: Person[] } | null>(null)
  let corner = $state('top-right')
  onMount(() => {
    document.documentElement.style.background = 'transparent'
    document.body.style.background = 'transparent'
    document.body.style.overflow = 'hidden'
    const T = (globalThis as any).__TAURI__
    T?.event.listen('overlay-state', (e: { payload: any }) => { st = e.payload })
    T?.event.listen('overlay-corner', (e: { payload: string }) => { corner = e.payload })
  })
  let bottom = $derived(corner.startsWith('bottom'))
  let right = $derived(corner.endsWith('right'))
</script>

<div class="ov" class:bottom class:right>
  {#if st && st.people.length}
    <div class="ch">{st.channel}</div>
    {#each st.people.slice(0, 9) as p}
      <div class="row" class:speaking={p.speaking && !p.muted}>
        <span class="av" style:background={p.color}>{p.initial}</span>
        <span class="nm">{p.name}{p.me ? ' (you)' : ''}</span>
        {#if p.muted || p.deafened}<svg class="mk" viewBox="0 0 24 24" aria-label="muted"><path d="M3 3l18 18M9 9v3a3 3 0 0 0 5.1 2.1M15 9.3V6a3 3 0 0 0-5.7-1.3M19 11a7 7 0 0 1-1.1 3.8M5 11a7 7 0 0 0 11.1 5.7M12 18v3" /></svg>{/if}
        {#if p.net}<svg class="mk net {p.net}" viewBox="0 0 24 24" aria-label="weak connection"><path d="M2 20h.01M7 20v-4M12 20v-8M17 20V8M22 4v16" /></svg>{/if}
      </div>
    {/each}
    {#if st.people.length > 9}<div class="more">+{st.people.length - 9} more</div>{/if}
  {/if}
</div>

<style>
  .ov { position: fixed; inset: 0; display: flex; flex-direction: column; gap: 4px; padding: 4px; align-items: flex-start; }
  .ov.right { align-items: flex-end; }
  .ov.bottom { justify-content: flex-end; }
  .ch { font: 600 11px var(--db-font); color: #efeaf6; background: rgba(21, 19, 28, 0.72); padding: 2px 8px; border-radius: 6px; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .row { display: flex; align-items: center; gap: 7px; max-width: 100%; padding: 3px 9px 3px 3px; background: rgba(21, 19, 28, 0.72); border-radius: 9px; color: #efeaf6; font: 600 13px var(--db-font); }
  .av { flex: none; width: 24px; height: 24px; display: grid; place-items: center; border-radius: 8px 8px 8px 3px; color: #15131c; font: 700 12px var(--db-font); box-shadow: 0 0 0 2px transparent; transition: box-shadow 0.15s; }
  .speaking .av { box-shadow: 0 0 0 2px #8fd1b0; }
  .speaking .nm { color: #ffffff; }
  .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mk { flex: none; width: 13px; height: 13px; fill: none; stroke: #ff7a8a; stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
  .mk.net { stroke: #f3d67a; }
  .mk.net.bad { stroke: #ff7a8a; }
  .more { font: 600 11px var(--db-font); color: #a59db6; background: rgba(21, 19, 28, 0.72); padding: 2px 8px; border-radius: 6px; }
  @media (prefers-reduced-motion: reduce) { .av { transition: none; } }
</style>
