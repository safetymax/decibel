<script lang="ts">
  import { onMount, tick } from 'svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { loadEmoji, recentEmoji, searchEmoji, useEmoji, type EmojiGroup } from '../lib/emoji'
  import Icon from '../lib/icons/Icon.svelte'
  import MothReaction from './MothReaction.svelte'
  import { MOTH_REACTIONS } from '../lib/mothreact'
  let { server, onpick, onclose, anchor }: { server?: ServerState | null; onpick: (e: string) => void; onclose: () => void; anchor?: HTMLElement | null } = $props()
  // Placed next to the button that opened it, fixed on screen: below the button when there is
  // room (reactions: the message stays in view), else above. Never scrolls the chat.
  const W = 352, H = 400
  let pos = $state<{ top: number; left: number } | null>(null)
  function place() {
    if (!anchor) return
    const r = anchor.getBoundingClientRect(), vh = innerHeight, vw = innerWidth
    const h = Math.min(H, vh * 0.7)
    const below = vh - r.bottom - 8 >= h
    const top = below ? r.bottom + 6 : Math.max(8, r.top - 6 - h)
    pos = { top, left: Math.max(8, Math.min(vw - W - 8, r.right - W)) }
  }
  // Unicode emoji are user content (allowed); the picker's own chrome uses SVG icons.

  let q = $state('')
  let groups = $state<EmojiGroup[]>([])
  let recent = $state(recentEmoji())
  let hover = $state('')
  let active = $state('')
  let body: HTMLDivElement
  let input: HTMLInputElement

  // Only categories near the visible area are rendered (the full set is ~1900 glyphs, which made
  // opening and scrolling slow); the others are empty blocks of the right height.
  let rendered = $state<Record<string, boolean>>({})
  const ROW = 37, COLS = 9
  const blockHeight = (n: number) => Math.ceil(n / COLS) * ROW
  let io: IntersectionObserver | null = null
  function lazy(el: HTMLElement, id: string) {
    io ??= new IntersectionObserver((es) => {
      const add: Record<string, boolean> = {}
      for (const e of es) if (e.isIntersecting) add[(e.target as HTMLElement).dataset.lazy!] = true
      if (Object.keys(add).length) rendered = { ...rendered, ...add }
    }, { root: body, rootMargin: '400px 0px' })
    el.dataset.lazy = id
    io.observe(el)
    return { destroy() { io?.unobserve(el) } }
  }
  onMount(() => {
    place()
    input?.focus({ preventScroll: true })
    loadEmoji().then((g) => { groups = g; rendered = { [g[0]?.id]: true } })
    return () => io?.disconnect()
  })
  /** One handler for the whole grid instead of one per emoji. */
  function over(e: PointerEvent) { const b = (e.target as HTMLElement).closest('button[data-n]') as HTMLElement | null; if (b) hover = b.dataset.n! }
  function click(e: MouseEvent) {
    const b = (e.target as HTMLElement).closest('button[data-e]') as HTMLElement | null
    if (b) pick(b.dataset.e!, b.dataset.custom == null)
  }

  let serverEmoji = $derived(server?.emoji ?? [])
  let custom = $derived(serverEmoji.filter((e) => !q || e.name.includes(q.toLowerCase().replace(/:/g, ''))))
  let found = $derived(q ? searchEmoji(groups, q) : [])
  let moths = $derived(q ? MOTH_REACTIONS.filter((r) => ('moth ' + r.label).toLowerCase().includes(q.toLowerCase().replace(/:/g, '').trim())) : MOTH_REACTIONS)
  /** Tabs: recent, this server's emoji, then the standard groups. */
  let tabs = $derived([
    ...(recent.length ? [{ id: 'recent', label: 'Recently used', icon: 'clock' }] : []),
    // built-in moth reactions: every server and DMs, drawn from code (lib/mothreact.ts)
    { id: 'moth', label: 'Moth', icon: 'moth' },
    ...(server && serverEmoji.length ? [{ id: 'server', label: server.server.name || 'This server', icon: 'image' }] : []),
    ...groups.map((g) => ({ id: g.id, label: g.label, icon: g.icon })),
  ])

  function pick(e: string, unicode = true) {
    if (unicode) { useEmoji(e); recent = recentEmoji() }
    onpick(e)
  }
  async function jump(id: string) {
    q = ''
    if (groups.some((g) => g.id === id)) rendered = { ...rendered, [id]: true }
    await tick()
    // Jump to the (non-sticky) marker: a sticky header already stuck at the top would not move
    // the scroll position, which made jumping backwards do nothing.
    const a = body?.querySelector<HTMLElement>(`[data-sec="${id}"]`)
    if (a && body) body.scrollTop = a.offsetTop
    active = id
  }
  /** Highlight the tab of the section at the top of the scroll area. */
  function spy() {
    if (!body) return
    const top = body.getBoundingClientRect().top + 4
    let cur = ''
    for (const el of body.querySelectorAll<HTMLElement>('[data-sec]')) if (el.getBoundingClientRect().top <= top) cur = el.dataset.sec!
    active = cur || tabs[0]?.id || ''
  }
  function key(e: KeyboardEvent) { if (e.key === 'Escape') { e.stopPropagation(); onclose() } }
</script>

<div class="picker menu-pop" class:fixed={!!pos} style:top={pos ? pos.top + 'px' : null} style:left={pos ? pos.left + 'px' : null} role="dialog" aria-label="Pick an emoji" tabindex="-1" onkeydown={key}>
  <div class="top">
    <input class="input" bind:this={input} placeholder="Search emoji" aria-label="Search emoji" bind:value={q} />
  </div>
  {#if !q}
    <div class="tabs" role="tablist" aria-label="Emoji categories">
      {#each tabs as t (t.id)}
        <button role="tab" aria-selected={active === t.id} class:on={active === t.id} title={t.label} aria-label={t.label} onclick={() => jump(t.id)}><Icon name={t.icon} size={16} /></button>
      {/each}
    </div>
  {/if}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions (the buttons inside handle keys) -->
  <div class="body" bind:this={body} onscroll={spy} onpointerover={over} onclick={click}>
    {#if q}
      {#if custom.length}
        <div class="sec faint">{server?.server.name || 'This server'}</div>
        <div class="grid">{#each custom as e (e.name)}<button data-e={`:${e.name}:`} data-n={`:${e.name}:`} data-custom aria-label={`:${e.name}:`}><img src={server?.fileUrl(e.hash)} alt={e.name} /></button>{/each}</div>
      {/if}
      {#if moths.length}
        <div class="sec faint">Moth</div>
        <div class="grid">{#each moths as r (r.token)}<button data-e={r.token} data-n={`Moth: ${r.label}`} data-custom aria-label={`Moth: ${r.label}`}><MothReaction e={r.token} size={28} /></button>{/each}</div>
      {/if}
      {#if found.length}
        <div class="sec faint">Emoji</div>
        <div class="grid">{#each found as x (x.e)}<button data-e={x.e} data-n={x.n} aria-label={x.n}>{x.e}</button>{/each}</div>
      {/if}
      {#if !custom.length && !found.length && !moths.length}<p class="faint none">{groups.length ? `Nothing matches "${q}".` : 'Loading…'}</p>{/if}
    {:else}
      {#if recent.length}
        <div class="anchor" data-sec="recent"></div><div class="sec faint">Recently used</div>
        <div class="grid">{#each recent as e (e)}<button data-e={e} data-n={e}>{e}</button>{/each}</div>
      {/if}
      <div class="anchor" data-sec="moth"></div><div class="sec faint">Moth</div>
      <div class="grid">{#each MOTH_REACTIONS as r (r.token)}<button data-e={r.token} data-n={`Moth: ${r.label}`} data-custom aria-label={`Moth: ${r.label}`}><MothReaction e={r.token} size={28} /></button>{/each}</div>
      {#if server && serverEmoji.length}
        <div class="anchor" data-sec="server"></div><div class="sec faint">{server.server.name || 'This server'}</div>
        <div class="grid">{#each serverEmoji as e (e.name)}<button data-e={`:${e.name}:`} data-n={`:${e.name}:`} data-custom aria-label={`:${e.name}:`}><img src={server.fileUrl(e.hash)} alt={e.name} loading="lazy" /></button>{/each}</div>
      {/if}
      {#each groups as g (g.id)}
        <div class="anchor" data-sec={g.id}></div><div class="sec faint">{g.label}</div>
        {#if rendered[g.id]}
          <div class="grid">{#each g.items as x (x.e)}<button data-e={x.e} data-n={x.n} aria-label={x.n}>{x.e}</button>{/each}</div>
        {:else}
          <div class="grid ph" use:lazy={g.id} style:height="{blockHeight(g.items.length)}px"></div>
        {/if}
      {:else}<p class="faint none">Loading…</p>{/each}
    {/if}
  </div>
  <div class="foot faint">{hover || 'Pick an emoji'}</div>
</div>
<button class="scrim" aria-label="Close" onclick={onclose}></button>

<style>
  .anchor { height: 0; }
  .picker.fixed { position: fixed; bottom: auto; right: auto; z-index: 60; }
  .picker { position: absolute; z-index: 30; bottom: calc(100% + 6px); right: 0; width: 352px; height: 400px; max-height: 70vh; display: flex; flex-direction: column; background: var(--db-rail); border: 1px solid var(--db-border); border-radius: var(--db-radius); box-shadow: var(--db-shadow); overflow: hidden; }
  .scrim { position: fixed; inset: 0; z-index: 29; background: none; border: 0; cursor: default; }
  .top { padding: 8px 8px 4px; }
  .top .input { width: 100%; box-sizing: border-box; }
  .tabs { display: flex; gap: 1px; padding: 2px 6px 4px; border-bottom: 1px solid var(--db-border); flex-wrap: nowrap; }
  .tabs button { flex: 1; min-width: 0; border: 0; background: none; height: 28px; border-radius: 6px; color: var(--db-text-3); display: grid; place-items: center; }
  .tabs button:hover { color: var(--db-text); background: var(--db-hover); }
  .tabs button.on { color: var(--db-accent); background: var(--db-active); }
  .body { position: relative; flex: 1; min-height: 0; overflow-y: auto; overflow-x: hidden; padding: 0 8px 8px; }
  .sec { position: sticky; top: 0; background: var(--db-rail); font-size: 0.6875rem; text-transform: uppercase; letter-spacing: 0.06em; padding: 8px 2px 4px; z-index: 1; }
  .grid { display: grid; grid-template-columns: repeat(9, minmax(0, 1fr)); gap: 1px; }
  .grid button { border: 0; background: none; font-size: 1.375rem; height: 36px; padding: 0; border-radius: 6px; display: grid; place-items: center; line-height: 1; overflow: hidden; }
  .grid button:hover { background: var(--db-hover); }
  img { width: 26px; height: 26px; object-fit: contain; }
  .none { font-size: 0.8125rem; padding: 10px 4px; }
  .foot { border-top: 1px solid var(--db-border); padding: 5px 10px; font-size: 0.75rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
