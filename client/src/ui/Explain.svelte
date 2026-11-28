<script lang="ts">
  // A small "?" next to a security/tech feature: click (or Enter) for a plain explanation.
  import { EXPLAIN } from '../lib/explain'
  import Icon from '../lib/icons/Icon.svelte'
  let { topic, size = 15 }: { topic: keyof typeof EXPLAIN | string; size?: number } = $props()
  let e = $derived(EXPLAIN[topic])
  let open = $state(false)
  let btn: HTMLButtonElement | undefined = $state()
  let pos = $state({ top: 0, left: 0 })
  function toggle(ev: MouseEvent) {
    ev.stopPropagation()
    if (!btn) return
    const r = btn.getBoundingClientRect(), W = 320
    pos = { top: Math.min(r.bottom + 6, innerHeight - 260), left: Math.max(8, Math.min(innerWidth - W - 8, r.left - 20)) }
    open = !open
  }
</script>

<svelte:window onkeydown={(ev) => { if (open && ev.key === 'Escape') open = false }} onclick={() => (open = false)} />
{#if e}
  <button bind:this={btn} type="button" class="q" aria-label={`What is this? ${e.title}`} aria-expanded={open} title="What is this?" onclick={toggle}><Icon name="help" {size} /></button>
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="pop" role="dialog" aria-label={e.title} style:top="{pos.top}px" style:left="{pos.left}px" onclick={(ev) => ev.stopPropagation()}>
      <b>{e.title}</b>
      <p>{e.what}</p>
      <p class="muted">{e.how}</p>
      {#if e.safe}<p class="safe"><Icon name="shield" size={14} /><span>{e.safe}</span></p>{/if}
    </div>
  {/if}
{/if}

<style>
  .q { display: inline-grid; place-items: center; vertical-align: middle; border: 0; background: none; padding: 1px; margin: 0 2px; color: var(--db-text-3); cursor: help; border-radius: 50%; }
  .q:hover, .q[aria-expanded='true'] { color: var(--db-text); }
  .pop { position: fixed; z-index: 120; width: 320px; padding: 12px 14px; border-radius: var(--db-radius); background: var(--db-surface); border: 1px solid var(--db-border); box-shadow: var(--db-shadow);
    font: 400 0.8438rem/1.45 var(--db-font-body, inherit); color: var(--db-text); text-transform: none; letter-spacing: normal; text-align: left; white-space: normal; }
  .pop b { display: block; margin-bottom: 4px; font: 600 0.9375rem var(--db-font-name); }
  .pop p { margin: 0 0 6px; }
  .pop p:last-child { margin-bottom: 0; }
  .safe { display: flex; gap: 6px; align-items: flex-start; color: var(--db-ok); }
  .safe :global(svg) { flex: none; margin-top: 2px; }
  .safe span { color: var(--db-text-2); }
</style>
