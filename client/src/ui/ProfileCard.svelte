<script lang="ts">
  import BotTag from './BotTag.svelte'
  // Profile card: theme, banner, avatar, styled name, pronouns, local time, about, widgets and the
  // member's profile effect (rendered from validated DEF only). `draft` = the studio's live preview.
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import type { Profile } from '../lib/state/profiles'
  import { renderEffect } from '../lib/def/render'
  import { openExternal } from '../lib/net/external'
  import { hour12, hourStyle } from '../lib/time'
  import Avatar from './Avatar.svelte'
  import NameText from './NameText.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  type Draft = Profile & { avatarUrl?: string; bannerUrl?: string; images?: Record<string, string> }
  import type { Snippet } from 'svelte'
  // children: extra sections (member card: roles, buttons) drawn inside the card, so the theme and the effect cover them too.
  let { server, token, draft = null, children }: { server: ServerState; token: string; draft?: Draft | null; children?: Snippet } = $props()
  let p = $derived(draft ?? server.profiles[token])
  let host: HTMLDivElement | undefined = $state()
  let own = $derived(token === server.token)
  const img = (h: string) => draft?.images?.[h] ?? server.fileUrl(h, app.settings.reduceMotion)
  let bannerUrl = $derived(draft?.bannerUrl ?? (p?.banner ? img(p.banner) : ''))
  let avatarUrl = $derived(draft?.avatarUrl ?? (p?.avatar ? img(p.avatar) : ''))
  let styled = $derived(app.settings.showNameStyles !== false || own)
  let theme = $derived(p?.theme && styled ? p.theme : null)

  // Local time, ticking once a minute.
  let now = $state(Date.now())
  $effect(() => { const t = setInterval(() => (now = Date.now()), 30_000); return () => clearInterval(t) })
  let localTime = $derived.by(() => {
    if (!p?.tz) return ''
    try { return new Date(now).toLocaleTimeString([], { hour: hourStyle(), minute: '2-digit', timeZone: p.tz, hour12: hour12() }) } catch { return '' }
  })

  $effect(() => {
    const def = p?.effect
    if (!host || !def || (!app.settings.showEffects && !own)) return
    const r = renderEffect(host, $state.snapshot(def) as any, { reduceMotion: app.settings.reduceMotion, assets: (h) => server.fileUrl(h) })
    return () => r.destroy()
  })
  function link(e: MouseEvent, url: string) {
    e.preventDefault()
    if (confirm(`Open this link in your browser?\n\n${url}`)) { if (!openExternal(url)) window.open(url, '_blank', 'noopener,noreferrer') }
  }
</script>

<div class="pc" class:themed={!!theme} bind:this={host} style:--accent={p?.accent ?? '#3a3d4a'} style:--top={theme?.top} style:--bottom={theme?.bottom}>
  <div class="banner">{#if bannerUrl}<img src={bannerUrl} alt="" />{/if}</div>
  <div class="avwrap"><span class="fxav" data-fx="avatar">
    <Avatar {server} {token} size={76} url={avatarUrl || undefined} deco={draft ? draft.decoration ?? null : undefined} />
  </span></div>
  <div class="txt">
    <div class="name"><span data-fx="name"><NameText {server} {token} style={draft ? draft.name_style ?? null : undefined} text={p?.name ?? server.displayName(token)} /></span><BotTag {server} {token} /></div>
    {#if p?.pronouns || localTime}
      <div class="sub">{#if p?.pronouns}<span>{p.pronouns}</span>{/if}{#if localTime}<span title={`Local time (${p?.tz})`}><Icon name="clock" size={12} /> {localTime} for them</span>{/if}</div>
    {/if}
    {#if p?.status}<div class="status muted">{p.status}</div>{/if}
    {#if p?.bio}<p class="bio">{p.bio}</p>{/if}
    {#each p?.widgets ?? [] as w, i (i)}
      <section class="w">
        {#if w.title}<h4>{w.title}</h4>{:else if w.kind === 'games'}<h4>Games</h4>{:else if w.kind === 'links'}<h4>Links</h4>{/if}
        {#if w.kind === 'text'}<p class="bio">{w.body}</p>
        {:else if w.kind === 'games'}
          <ul class="games">
            {#each w.items ?? [] as g, j (j)}
              <li>{#if g.image}<img src={img(g.image)} alt="" />{:else}<span class="gph"><Icon name="gamepad" size={16} /></span>{/if}
                <span class="gt"><b>{g.title}</b>{#if g.note}<small>{g.note}</small>{/if}</span></li>
            {/each}
          </ul>
        {:else}
          <ul class="links">{#each w.items ?? [] as l, j (j)}<li><a href={l.url} onclick={(e) => link(e, l.url!)} title={l.url}><Icon name="link" size={13} /> {l.label}</a></li>{/each}</ul>
        {/if}
      </section>
    {/each}
    {#if !p}<p class="faint small">This member has not set up a profile on this server.</p>{/if}
  </div>
  {#if children}<div class="extra">{@render children()}</div>{/if}
</div>

<style>
  .pc { position: relative; isolation: isolate; border-radius: inherit; }
  .pc.themed { background: linear-gradient(180deg, var(--top), var(--bottom)); }
  .pc > :not([data-fx-root]) { position: relative; z-index: 1; }
  .banner { height: 96px; background: var(--accent); }
  .themed .banner { background: color-mix(in srgb, var(--top) 70%, white 10%); }
  .banner img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .avwrap { position: absolute !important; top: 56px; left: 16px; border: 5px solid var(--db-rail); border-radius: var(--db-shape-avatar); display: flex; background: var(--db-rail); }
  .themed .avwrap { border-color: var(--top); background: var(--top); }
  .fxav { display: inline-flex; border-radius: var(--db-shape-avatar); }
  .av { width: 76px; height: 76px; border-radius: var(--db-shape-avatar); object-fit: cover; display: block; }
  .txt { padding: 46px 16px 12px; }
  .themed .txt, .themed .extra { background: color-mix(in srgb, var(--db-rail) 55%, transparent); }
  .themed .txt:last-child, .themed .extra { border-radius: 0 0 var(--db-radius) var(--db-radius); }
  .avwrap { z-index: 2 !important; }
  .name { font-size: 1.1875rem; font-weight: 700; }
  .sub { display: flex; gap: 10px; flex-wrap: wrap; font-size: 0.8125rem; color: var(--db-text-2); margin-top: 1px; }
  .sub span { display: inline-flex; align-items: center; gap: 4px; }
  .status { font-size: 0.8438rem; }
  .bio { white-space: pre-wrap; margin: 8px 0 0; font-size: 0.875rem; }
  .w { margin-top: 12px; }
  h4 { margin: 0 0 6px; font-size: 0.6875rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--db-text-3); }
  .games, .links { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
  .games li { display: flex; gap: 8px; align-items: center; }
  .games img, .gph { width: 40px; height: 40px; flex: none; border-radius: 6px; object-fit: cover; background: var(--db-surface-3); display: grid; place-items: center; color: var(--db-text-3); }
  .gt { display: flex; flex-direction: column; min-width: 0; font-size: 0.8438rem; }
  .gt small { color: var(--db-text-3); font-size: 0.75rem; }
  .links { display: flex; flex-wrap: wrap; gap: 6px; }
  .links a { display: inline-flex; gap: 4px; align-items: center; padding: 3px 8px; border-radius: 999px; background: var(--db-surface-2); color: var(--db-text); font-size: 0.8125rem; text-decoration: none; }
  .links a:hover { background: var(--db-surface-3); }
  .small { font-size: 0.8125rem; margin: 6px 0 0; }
</style>
