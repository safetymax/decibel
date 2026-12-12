<script lang="ts">
  import { mothSvg } from '../lib/mascot'
  import Explain from './Explain.svelte'
  // Profile Studio (Self Expression Update): one profile for all servers, with per-server changes.
  // Scope "Everywhere" edits the main profile; picking a server edits only that server, and every
  // field changed there becomes an override (with "use my main" to undo). Live previews show the
  // card, a chat message, the member list and a voice tile.
  import { untrack } from 'svelte'
  import { app } from '../lib/state/app.svelte'
  import { validateDEF, type DEF } from '../lib/def/validate'
  import { PRESETS } from '../lib/def/presets'
  import { NAME_FONTS, fieldsOf, type ProfileFields, type Widget, type NameStyle, type Decoration, type Nameplate as Plate } from '../lib/state/profiles'
  import { FIELD_KEYS, norm, type FieldKey } from '../lib/state/myprofile.svelte'
  import { stable } from '../lib/dirty'
  import ProfileCard from './ProfileCard.svelte'
  import NameText from './NameText.svelte'
  import Avatar from './Avatar.svelte'
  import Nameplate from './Nameplate.svelte'
  import ImageCrop from './ImageCrop.svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { scope: initialScope = 'all', full = false }: { scope?: string; full?: boolean } = $props()
  const mp = () => app.myProfile
  const srv = () => app.servers.find((s) => s.hostPort === scope) ?? app.active ?? app.servers[0]

  function startMain(): ProfileFields {
    const m = mp()?.main
    if (m) return structuredClone($state.snapshot(m)) as ProfileFields
    const s = app.active ?? app.servers[0]
    const p = s?.profiles[s.token]
    return p ? fieldsOf(structuredClone($state.snapshot(p))) : { name: app.activeAccount?.label ?? '', accent: '#ff8f7e' }
  }
  let scope = $state(untrack(() => initialScope))
  let main = $state<ProfileFields>(untrack(startMain))
  let overrides = $state<Record<string, Partial<ProfileFields>>>(untrack(() => structuredClone($state.snapshot(mp()?.overrides ?? {}))))
  let images = $state<Record<string, string>>({}) // hash -> object URL for previews
  let busy = $state(false), msg = $state(''), err = $state('')
  let advanced = $state(false)

  const snap = () => stable({ main: $state.snapshot(main), overrides: $state.snapshot(overrides) })
  let baseline = $state(untrack(snap))
  let dirty = $derived(snap() !== baseline)
  $effect(() => {
    const guard = () => dirty
    app.leaveGuard = guard
    return () => { if (app.leaveGuard === guard) app.leaveGuard = null }
  })

  // ---- field access in the current scope ----
  let ov = $derived(scope === 'all' ? null : overrides[scope] ?? {})
  let cur = $derived<ProfileFields>(scope === 'all' ? main : ({ ...main, ...(overrides[scope] ?? {}) } as ProfileFields))
  const overridden = (k: FieldKey) => !!ov && k in ov
  function set<K extends FieldKey>(k: K, v: ProfileFields[K]) {
    if (scope === 'all') { (main as any)[k] = v; return }
    overrides = { ...overrides, [scope]: { ...(overrides[scope] ?? {}), [k]: v } }
  }
  function useMain(k: FieldKey) {
    const { [k]: _, ...rest } = overrides[scope] ?? {}
    overrides = { ...overrides, [scope]: rest }
  }

  // ---- images ----
  let cropping = $state<{ file: File; kind: 'avatar' | 'banner' | 'nameplate'; apply: (hash: string) => void } | null>(null)
  /** crop: open the fit dialog first (avatar square, banner 10:3). */
  async function pick(e: Event, apply: (hash: string) => void, crop?: 'avatar' | 'banner' | 'nameplate') {
    const input = e.target as HTMLInputElement
    const f = input.files?.[0]
    input.value = '' // picking the same file again opens it again
    if (!f) return
    if (f.size > 8 << 20) { err = 'That image is larger than 8 MB.'; return }
    if (crop) { cropping = { file: f, kind: crop, apply }; return }
    await keep(f, apply)
  }
  async function keep(b: Blob, apply: (hash: string) => void) {
    const hash = await mp().addImage(b)
    images = { ...images, [hash]: URL.createObjectURL(b) }
    apply(hash)
  }
  // Previews of stored images that the preview server may not have yet.
  $effect(() => {
    const hs = [cur.avatar, cur.banner, cur.nameplate?.image, ...(cur.widgets ?? []).flatMap((w) => (w.items ?? []).map((i) => i.image))].filter((h): h is string => !!h && !images[h])
    for (const h of hs) mp()?.imageUrl(h).then((u) => { if (u) images = { ...images, [h]: u } })
  })

  // ---- name style ----
  let ns = $derived<NameStyle>(cur.name_style ?? {})
  function setNs(p: Partial<NameStyle>) { set('name_style', { ...ns, ...p }) }

  // ---- nameplate + decoration ----
  let plate = $derived<Plate | null>(cur.nameplate ?? null)
  let deco = $derived<Decoration | null>(cur.decoration ?? null)
  const PLATES: [string, string][] = [['#ff8f7e', '#f3d67a'], ['#3cf0ff', '#ff4fd8'], ['#2c7a7b', '#9db7d5'], ['#7b2ff7', '#f107a3'], ['#f3d67a', '#5bd18b'], ['#334155', '#94a3b8']]
  const DECOS: Decoration['style'][] = ['ring', 'double', 'glow', 'dashed', 'dots']
  function setDeco(p: Partial<Decoration> | null) { set('decoration', p === null ? null : { ...(deco ?? {}), ...p }) }

  // ---- widgets ----
  let widgets = $derived<Widget[]>(cur.widgets ?? [])
  function setWidgets(ws: Widget[]) { set('widgets', ws) }
  function addWidget(kind: Widget['kind']) {
    const w: Widget = kind === 'text' ? { kind, title: '', body: '' } : kind === 'games' ? { kind, title: '', items: [{ title: '', note: '' }] } : { kind, title: '', items: [{ label: '', url: 'https://' }] }
    setWidgets([...widgets, w])
  }
  function editWidget(i: number, fn: (w: Widget) => void) { const ws = structuredClone($state.snapshot(widgets)) as Widget[]; fn(ws[i]); setWidgets(ws) }
  function moveWidget(i: number, d: number) { const ws = [...widgets]; const [w] = ws.splice(i, 1); ws.splice(i + d, 0, w); setWidgets(ws) }

  // ---- effect ----
  let profileEffect = $derived(cur.effect ?? null)
  let effectCheck = $derived(profileEffect ? validateDEF($state.snapshot(profileEffect)) : { ok: true as const })
  let effectText = $state('')
  function setEffect(d: DEF | null) { set('effect', d ? structuredClone(d) : null); effectText = d ? JSON.stringify(d, null, 2) : '' }

  // ---- local time ----
  const myTz = Intl.DateTimeFormat().resolvedOptions().timeZone

  // ---- save ----
  let problems = $derived.by(() => {
    const p: string[] = []
    if (!main.name?.trim()) p.push('Your name can\'t be empty.')
    for (const [h, o] of Object.entries(overrides)) if ('name' in o && !o.name?.trim()) p.push(`Your name on ${app.servers.find((s) => s.hostPort === h)?.server.name ?? h} can't be empty.`)
    if (!effectCheck.ok) p.push(effectCheck.error === 'def_flash' ? 'The effect changes brightness too quickly. Make it slower or the change smaller.' : effectCheck.msg)
    return p
  })
  async function save() {
    err = ''; msg = ''; busy = true
    try {
      // Drop overrides that match the main profile (nothing to keep).
      const clean: Record<string, Partial<ProfileFields>> = {}
      for (const [h, o] of Object.entries($state.snapshot(overrides) as Record<string, Partial<ProfileFields>>)) {
        const keep: Partial<ProfileFields> = {}
        for (const k of FIELD_KEYS) if (k in o && norm({ [k]: (o as any)[k] }) !== norm({ [k]: (main as any)[k] })) (keep as any)[k] = (o as any)[k]
        if (Object.keys(keep).length) clean[h] = keep
      }
      overrides = clean
      await mp().save(app.servers, $state.snapshot(main) as ProfileFields, clean)
      app.dm?.shareProfiles().catch(() => {})
      const failed = Object.keys(mp().errors)
      msg = failed.length ? '' : `Saved. ${app.servers.filter((s) => s.status === 'ready').length} server(s) show it now.`
      if (failed.length) err = 'Some servers did not take it: ' + failed.map((h) => `${app.servers.find((s) => s.hostPort === h)?.server.name ?? h} (${mp().errors[h]})`).join(', ')
      baseline = snap()
    } catch (e: any) { err = e?.msg ?? e?.message ?? String(e) }
    busy = false
  }
  function discard() {
    main = startMain()
    overrides = structuredClone($state.snapshot(mp()?.overrides ?? {}))
    baseline = snap()
  }
  let preview = $derived({ v: 1 as const, server_fp: srv()?.fp ?? '', updated_at: 0, ...cur, name: cur.name || '?', effect: effectCheck.ok ? cur.effect ?? undefined : undefined,
    theme: cur.theme ?? undefined, name_style: cur.name_style ?? undefined, tz: cur.tz || undefined, images,
    avatarUrl: cur.avatar ? images[cur.avatar] : undefined, bannerUrl: cur.banner ? images[cur.banner] : undefined })
  let scopeName = $derived(scope === 'all' ? '' : app.servers.find((s) => s.hostPort === scope)?.server.name ?? scope)
</script>

{#snippet over(k: FieldKey)}
  {#if scope !== 'all'}
    {#if overridden(k)}<button class="ovr on" title="This server shows something different here" onclick={() => useMain(k)}>Only on {scopeName} · use my main</button>
    {:else}<span class="ovr">Same everywhere</span>{/if}
  {/if}
{/snippet}

{#if cropping}
  {@const c = cropping}
  <ImageCrop file={c.file} kind={c.kind} oncancel={() => (cropping = null)} ondone={(b) => { const ap = c.apply; cropping = null; keep(b, ap) }} />
{/if}
<div class="studio" class:full>
  <div class="form">
    {#if full}<header class="hdr"><h2>Your profile</h2><button class="icon-btn" title="Close" onclick={() => app.closeView()}><Icon name="x" /></button></header>{/if}
    {#if dirty}
      <div class="unsaved" role="status"><Icon name="edit" size={16} /><span>Unsaved changes</span>
        <button class="btn ghost small" onclick={discard}>Discard</button><button class="btn primary small" onclick={save} disabled={busy || problems.length > 0}>{busy ? 'Saving…' : 'Save'}</button></div>
    {/if}
    <div class="scope">
      <span class="faint">Editing</span>
      <select class="input" bind:value={scope} aria-label="Which profile you edit">
        <option value="all">Everywhere (my main profile)</option>
        {#each app.servers as s (s.hostPort)}<option value={s.hostPort}>Only on {s.server.name || s.hostPort}{overrides[s.hostPort] && Object.keys(overrides[s.hostPort]).length ? ' (has changes)' : ''}</option>{/each}
      </select>
    </div>
    <p class="muted small">{scope === 'all' ? 'Every server shows this profile. Pick a server above to change something just there.' : `Changes here apply only to ${scopeName}. Everything else comes from your main profile.`} Your profile is signed by you; servers show it but can't change it. <Explain topic="identity" size={13} /></p>

    <h3>Basics</h3>
    <label class="field"><span>Display name {@render over('name')}</span><input class="input" value={cur.name} oninput={(e) => set('name', (e.target as HTMLInputElement).value)} maxlength="32" /></label>
    <div class="two">
      <label class="field"><span>Pronouns {@render over('pronouns')}</span><input class="input" value={cur.pronouns ?? ''} oninput={(e) => set('pronouns', (e.target as HTMLInputElement).value)} maxlength="40" placeholder="e.g. she/her" /></label>
      <label class="field"><span>Status {@render over('status')}</span><input class="input" value={cur.status ?? ''} oninput={(e) => set('status', (e.target as HTMLInputElement).value)} maxlength="64" placeholder="What are you up to?" /></label>
    </div>
    <label class="field"><span>About me {@render over('bio')}</span><textarea class="input" rows="4" value={cur.bio ?? ''} oninput={(e) => set('bio', (e.target as HTMLTextAreaElement).value)} maxlength="1000"></textarea></label>
    <label class="check"><input type="checkbox" checked={!!cur.tz} onchange={(e) => set('tz', (e.target as HTMLInputElement).checked ? myTz : '')} />
      <span><b>Show my local time</b> {@render over('tz')}<br /><small class="faint">Others see what time it is for you ({myTz}), so they know if you're asleep. Off by default.</small></span></label>

    <h3>Pictures and colors</h3>
    <div class="three">
      <div class="field"><span>Avatar {@render over('avatar')}</span>
        <label class="btn small file"><Icon name="image" size={16} /> Choose<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={(e) => pick(e, (h) => set('avatar', h), 'avatar')} /></label>
        {#if cur.avatar}<button class="link" onclick={() => set('avatar', '')}>Remove</button>{/if}</div>
      <div class="field"><span>Banner {@render over('banner')}</span>
        <label class="btn small file"><Icon name="image" size={16} /> Choose<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={(e) => pick(e, (h) => set('banner', h), 'banner')} /></label>
        {#if cur.banner}<button class="link" onclick={() => set('banner', '')}>Remove</button>{/if}</div>
      <label class="field"><span>Accent {@render over('accent')}</span><input class="input color" type="color" value={cur.accent} oninput={(e) => set('accent', (e.target as HTMLInputElement).value)} /></label>
    </div>
    <div class="field"><span>Card theme {@render over('theme')}</span>
      <div class="themes">
        <button class="sw none" class:on={!cur.theme} onclick={() => set('theme', null)} title="No theme">None</button>
        {#each [['#1b1530', '#ff8f7e'], ['#0f2027', '#2c7a7b'], ['#2b1055', '#7597de'], ['#3a1c1c', '#f3d67a'], ['#101418', '#5b6b7a'], ['#2d0b2a', '#ff5fa2']] as [t, b] (t + b)}
          <button class="sw" class:on={cur.theme?.top === t && cur.theme?.bottom === b} style:background={`linear-gradient(180deg, ${t}, ${b})`} aria-label={`Theme ${t} to ${b}`} onclick={() => set('theme', { top: t, bottom: b })}></button>
        {/each}
        {#if cur.theme}
          <label class="mini">Top <input type="color" value={cur.theme.top} oninput={(e) => set('theme', { ...cur.theme!, top: (e.target as HTMLInputElement).value })} /></label>
          <label class="mini">Bottom <input type="color" value={cur.theme.bottom} oninput={(e) => set('theme', { ...cur.theme!, bottom: (e.target as HTMLInputElement).value })} /></label>
        {/if}
      </div>
    </div>

    <h3>Name style {@render over('name_style')}</h3>
    <p class="muted small">How your name looks in chat, the member list and voice. Others can turn name styles off for themselves.</p>
    <div class="fonts" role="radiogroup" aria-label="Name font">
      {#each NAME_FONTS as f (f.id)}
        <button role="radio" aria-checked={(ns.font ?? 'default') === f.id} class:on={(ns.font ?? 'default') === f.id} onclick={() => setNs({ font: f.id })}>
          <span class="fp" style:font-family={f.css}>{cur.name || 'Name'}</span><small>{f.label}</small></button>
      {/each}
    </div>
    <div class="colors">
      <span class="faint small">Colors</span>
      {#each ns.colors ?? [] as c, i (i)}
        <span class="cpick"><input type="color" value={c} aria-label={`Name color ${i + 1}`} oninput={(e) => { const cs = [...(ns.colors ?? [])]; cs[i] = (e.target as HTMLInputElement).value; setNs({ colors: cs }) }} />
          <button class="x" title="Remove color" aria-label="Remove color" onclick={() => setNs({ colors: (ns.colors ?? []).filter((_, j) => j !== i) })}><Icon name="x" size={12} /></button></span>
      {/each}
      {#if (ns.colors ?? []).length < 4}<button class="btn small" onclick={() => setNs({ colors: [...(ns.colors ?? []), ns.colors?.length ? '#f3d67a' : '#ff8f7e'] })}><Icon name="plus" size={14} /> {ns.colors?.length ? 'Add a color (gradient)' : 'Color my name'}</button>{/if}
      <label class="mini">Glow <input type="range" min="0" max="1000" step="50" value={ns.glow ?? 0} oninput={(e) => setNs({ glow: Number((e.target as HTMLInputElement).value) })} /></label>
    </div>

    <h3>Nameplate {@render over('nameplate')}</h3>
    <p class="muted small">Art behind your name in member lists. It fades out so your name stays readable.</p>
    <div class="themes">
      <button class="sw none" class:on={!plate} onclick={() => set('nameplate', null)}>None</button>
      {#each PLATES as [a, b] (a + b)}
        <button class="sw wide" class:on={plate?.colors?.[0] === a && plate?.colors?.[1] === b} style:background={`linear-gradient(90deg, ${a}, ${b})`} aria-label={`Nameplate ${a} to ${b}`} onclick={() => set('nameplate', { colors: [a, b], angle: 90 })}></button>
      {/each}
      <label class="btn small file"><Icon name="image" size={14} /> Picture<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden onchange={(e) => pick(e, (h) => set('nameplate', { image: h, opacity: plate?.opacity }), 'nameplate')} /></label>
    </div>
    {#if plate}
      <div class="colors">
        {#if plate.colors}
          {#each plate.colors as c, i (i)}<span class="cpick"><input type="color" value={c} aria-label={`Nameplate color ${i + 1}`} oninput={(e) => { const cs = [...plate!.colors!]; cs[i] = (e.target as HTMLInputElement).value; set('nameplate', { ...plate!, colors: cs }) }} /></span>{/each}
          {#if plate.colors.length < 4}<button class="btn small" onclick={() => set('nameplate', { ...plate!, colors: [...plate!.colors!, '#ffffff'] })}><Icon name="plus" size={14} /> Color</button>{/if}
          {#if plate.colors.length > 2}<button class="btn small" onclick={() => set('nameplate', { ...plate!, colors: plate!.colors!.slice(0, -1) })}>Fewer</button>{/if}
          <label class="mini">Angle <input type="range" min="0" max="359" value={plate.angle ?? 90} oninput={(e) => set('nameplate', { ...plate!, angle: Number((e.target as HTMLInputElement).value) })} /></label>
        {/if}
        <label class="mini">Strength <input type="range" min="100" max="1000" step="50" value={plate.opacity || 600} oninput={(e) => set('nameplate', { ...plate!, opacity: Number((e.target as HTMLInputElement).value) })} /></label>
      </div>
    {/if}

    <h3>Avatar decoration {@render over('decoration')}</h3>
    <p class="muted small">A frame around your picture and, if you like, a moth on its corner. Others can turn decorations off with profile effects.</p>
    <div class="themes">
      <button class="sw none" class:on={!deco?.style} onclick={() => setDeco(deco?.moth ? { style: undefined } : null)}>No frame</button>
      {#each DECOS as st (st)}<button class="sw none" class:on={deco?.style === st} onclick={() => setDeco({ style: st })}>{st === 'ring' ? 'Ring' : st === 'double' ? 'Double' : st === 'glow' ? 'Glow' : st === 'dashed' ? 'Dashed' : 'Dots'}</button>{/each}
    </div>
    <div class="themes" role="radiogroup" aria-label="Moth on your picture">
      <span class="faint small">A moth on your picture</span>
      {#each [[undefined, 'None'], ['rosie', 'Rosie'], ['luna', 'Luna'], ['dusk', 'Dusk']] as [m, label] (label)}
        <button class="sw none" role="radio" aria-checked={(deco?.moth ?? undefined) === m} class:on={(deco?.moth ?? undefined) === m} onclick={() => setDeco(m || deco?.style ? { moth: m as Decoration['moth'] } : null)}>{#if m}<span class="mini-moth" aria-hidden="true">{@html mothSvg(m as 'rosie', 'perched', 26)}</span>{/if}{label}</button>
      {/each}
    </div>
    {#if deco?.style}
      <div class="colors">
        <span class="faint small">Colors</span>
        <span class="cpick"><input type="color" value={deco.colors?.[0] ?? cur.accent} aria-label="Frame color" oninput={(e) => setDeco({ colors: [(e.target as HTMLInputElement).value, ...(deco?.colors?.slice(1) ?? [])] })} /></span>
        <span class="cpick"><input type="color" value={deco.colors?.[1] ?? deco.colors?.[0] ?? cur.accent} aria-label="Second frame color" oninput={(e) => setDeco({ colors: [deco?.colors?.[0] ?? cur.accent, (e.target as HTMLInputElement).value] })} /></span>
        <label class="mini"><input type="checkbox" checked={!!deco.spin} onchange={(e) => setDeco({ spin: (e.target as HTMLInputElement).checked })} /> Turn the colors slowly</label>
      </div>
    {/if}
    <div class="row">
    </div>

    <h3>Widgets {@render over('widgets')}</h3>
    <p class="muted small">Blocks on your profile card: games you play, your links, or anything else you want to say.</p>
    {#each widgets as w, i (i)}
      <div class="widget">
        <div class="whead"><b>{w.kind === 'games' ? 'Games' : w.kind === 'links' ? 'Links' : 'Text'}</b>
          <input class="input wt" placeholder="Title (optional)" maxlength="40" value={w.title ?? ''} oninput={(e) => editWidget(i, (x) => (x.title = (e.target as HTMLInputElement).value))} />
          <button class="icon-btn" title="Move up" disabled={i === 0} onclick={() => moveWidget(i, -1)}><Icon name="chevron" size={14} /></button>
          <button class="icon-btn flip" title="Move down" disabled={i === widgets.length - 1} onclick={() => moveWidget(i, 1)}><Icon name="chevron" size={14} /></button>
          <button class="icon-btn" title="Remove widget" onclick={() => setWidgets(widgets.filter((_, j) => j !== i))}><Icon name="trash" size={14} /></button></div>
        {#if w.kind === 'text'}
          <textarea class="input" rows="3" maxlength="1000" value={w.body ?? ''} oninput={(e) => editWidget(i, (x) => (x.body = (e.target as HTMLTextAreaElement).value))}></textarea>
        {:else if w.kind === 'games'}
          {#each w.items ?? [] as g, j (j)}
            <div class="item">
              <label class="cover" title="Cover image">{#if g.image && images[g.image]}<img src={images[g.image]} alt="" />{:else}<Icon name="image" size={16} />{/if}
                <input type="file" accept="image/png,image/jpeg,image/webp" hidden onchange={(e) => pick(e, (h) => editWidget(i, (x) => (x.items![j].image = h)))} /></label>
              <input class="input" placeholder="Game" maxlength="64" value={g.title ?? ''} oninput={(e) => editWidget(i, (x) => (x.items![j].title = (e.target as HTMLInputElement).value))} />
              <input class="input" placeholder="Note (e.g. main: healer)" maxlength="120" value={g.note ?? ''} oninput={(e) => editWidget(i, (x) => (x.items![j].note = (e.target as HTMLInputElement).value))} />
              <button class="icon-btn" title="Remove" onclick={() => editWidget(i, (x) => x.items!.splice(j, 1))}><Icon name="x" size={14} /></button>
            </div>
          {/each}
          {#if (w.items ?? []).length < 12}<button class="btn small" onclick={() => editWidget(i, (x) => x.items!.push({ title: '', note: '' }))}><Icon name="plus" size={14} /> Add a game</button>{/if}
        {:else}
          {#each w.items ?? [] as l, j (j)}
            <div class="item">
              <input class="input" placeholder="Label" maxlength="40" value={l.label ?? ''} oninput={(e) => editWidget(i, (x) => (x.items![j].label = (e.target as HTMLInputElement).value))} />
              <input class="input" placeholder="https://…" maxlength="290" value={l.url ?? ''} oninput={(e) => editWidget(i, (x) => (x.items![j].url = (e.target as HTMLInputElement).value))} />
              <button class="icon-btn" title="Remove" onclick={() => editWidget(i, (x) => x.items!.splice(j, 1))}><Icon name="x" size={14} /></button>
            </div>
          {/each}
          {#if (w.items ?? []).length < 8}<button class="btn small" onclick={() => editWidget(i, (x) => x.items!.push({ label: '', url: 'https://' }))}><Icon name="plus" size={14} /> Add a link</button>{/if}
        {/if}
      </div>
    {/each}
    {#if widgets.length < 8}
      <div class="row"><button class="btn small" onclick={() => addWidget('games')}><Icon name="gamepad" size={14} /> Games</button>
        <button class="btn small" onclick={() => addWidget('links')}><Icon name="link" size={14} /> Links</button>
        <button class="btn small" onclick={() => addWidget('text')}><Icon name="list" size={14} /> Text</button></div>
    {/if}

    <h3>Profile effect {@render over('effect')}</h3>
    <p class="muted small">Effects play on your profile card. They can't run code, and anything that flashes is rejected. <Explain topic="flashCheck" size={13} /></p>
    <div class="presets">
      <button class="preset" class:on={!profileEffect} onclick={() => setEffect(null)}><b>None</b><small class="faint">No profileEffect</small></button>
      {#each PRESETS as pr (pr.name)}<button class="preset" class:on={profileEffect && JSON.stringify(profileEffect) === JSON.stringify(pr.def)} onclick={() => setEffect(pr.def)}><b>{pr.name}</b><small class="faint">{pr.description}</small></button>{/each}
    </div>
    <button class="link" onclick={() => { advanced = !advanced; effectText = profileEffect ? JSON.stringify(profileEffect, null, 2) : '' }}>{advanced ? 'Hide' : 'Show'} advanced profileEffect editor (JSON)</button>
    {#if advanced}<textarea class="input mono" rows="10" bind:value={effectText} oninput={() => { try { set('effect', effectText.trim() ? JSON.parse(effectText) : null) } catch { /* keep typing */ } }}></textarea>{/if}

    {#each problems as p}<p class="error-text">{p}</p>{/each}
    {#if err}<p class="error-text">{err}</p>{/if}
    {#if msg}<p class="ok">{msg}</p>{/if}
    <div class="row"><button class="btn primary" onclick={save} disabled={busy || problems.length > 0 || !dirty}><Icon name="check" size={16} /> {busy ? 'Saving…' : 'Save profile'}</button></div>
  </div>

  <aside class="preview" aria-label="Preview">
    {#if srv()}
      {@const s = srv()!}
      <div class="faint label">Profile card{scope !== 'all' ? ` on ${scopeName}` : ''}</div>
      <div class="cardbox"><ProfileCard server={s} token={s.token} draft={preview as any} /></div>
      <div class="faint label">In chat</div>
      <div class="chat">
        <span class="cav"><Avatar server={s} token={s.token} size={36} url={cur.avatar ? images[cur.avatar] : undefined} deco={deco?.style ? deco : null} /></span>
        <div><div class="cn"><NameText server={s} token={s.token} style={cur.name_style ?? null} text={cur.name || '?'} /> <span class="faint tm">Today at 20:15</span></div>
          <div>Anyone up for a round tonight?</div></div>
      </div>
      <div class="faint label">Member list and voice</div>
      <div class="rows">
        <div class="mrow plated"><Nameplate server={s} token={s.token} plate={plate} imageUrl={plate?.image ? images[plate.image] : undefined} /><span class="mav"><Avatar server={s} token={s.token} size={28} url={cur.avatar ? images[cur.avatar] : undefined} deco={deco?.style ? deco : null} /></span><NameText server={s} token={s.token} style={cur.name_style ?? null} text={cur.name || '?'} /></div>
        <div class="mrow voice"><Icon name="speaker" size={14} /><span class="mav ring">{#if cur.avatar && images[cur.avatar]}<img src={images[cur.avatar]} alt="" />{:else}<Avatar server={s} token={s.token} size={22} />{/if}</span><NameText server={s} token={s.token} style={cur.name_style ?? null} text={cur.name || '?'} /></div>
      </div>
      {#if app.settings.reduceMotion}<p class="faint small">Reduce motion is on, so effects show a still frame.</p>{/if}
    {:else}
      <p class="muted">Join a server to see previews.</p>
    {/if}
  </aside>
</div>

<style>
  .mini-moth { display: inline-flex; margin-right: 4px; vertical-align: middle; }
  .studio { display: flex; gap: 28px; align-items: flex-start; }
  .studio.full { flex: 1; overflow-y: auto; padding: 28px 36px; }
  .form { flex: 1; min-width: 0; max-width: 600px; }
  .hdr { display: flex; justify-content: space-between; align-items: center; }
  h2 { margin: 0; }
  h3 { margin: 24px 0 6px; display: flex; align-items: center; gap: 8px; }
  .small { font-size: 0.8125rem; }
  .unsaved { position: sticky; top: 0; z-index: 5; display: flex; align-items: center; gap: 10px; margin: 0 0 12px; padding: 10px 14px; background: var(--db-surface-2); border: 1px solid var(--db-warn); border-radius: var(--db-radius); }
  .unsaved span { flex: 1; }
  .scope { display: flex; align-items: center; gap: 10px; }
  .scope select { max-width: 360px; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .three { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
  .field > span { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .ovr { font-size: 0.6875rem; font-weight: 600; text-transform: none; letter-spacing: 0; color: var(--db-text-3); border: 0; background: none; padding: 0; }
  .ovr.on { color: var(--db-accent); text-decoration: underline; cursor: pointer; }
  .color { height: 40px; padding: 4px; }
  .file { cursor: pointer; align-self: flex-start; }
  .link { border: 0; background: none; color: var(--db-text-2); text-decoration: underline; padding: 0; font-size: 0.8125rem; text-align: left; margin: 6px 0; }
  .themes { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .sw { width: 34px; height: 34px; border-radius: 8px; border: 2px solid transparent; padding: 0; }
  .sw.none { width: auto; padding: 0 10px; background: var(--db-surface-2); color: var(--db-text-2); font-size: 0.75rem; }
  .sw.on { border-color: var(--db-text); }
  .mini { display: inline-flex; align-items: center; gap: 6px; font-size: 0.75rem; color: var(--db-text-2); }
  .mini input[type=color] { width: 34px; height: 26px; border: 0; padding: 0; background: none; }
  .fonts { display: grid; grid-template-columns: repeat(auto-fill, minmax(120px, 1fr)); gap: 6px; margin: 8px 0; }
  .fonts button { border: 1px solid var(--db-border); background: var(--db-surface); border-radius: var(--db-radius); padding: 8px; display: flex; flex-direction: column; gap: 2px; text-align: left; }
  .fonts button.on { border-color: var(--db-accent); background: var(--db-accent-soft); }
  .fp { font-size: 1.0625rem; color: var(--db-text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .fonts small { color: var(--db-text-3); font-size: 0.6875rem; }
  .colors { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .cpick { display: inline-flex; align-items: center; background: var(--db-surface-2); border-radius: 8px; padding: 2px 2px 2px 4px; }
  .cpick input { width: 30px; height: 24px; border: 0; padding: 0; background: none; }
  .x { border: 0; background: none; color: var(--db-text-3); padding: 2px; display: grid; place-items: center; }
  .widget { border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 10px; margin: 8px 0; display: grid; gap: 6px; background: var(--db-surface); }
  .whead { display: flex; align-items: center; gap: 6px; }
  .wt { flex: 1; }
  .flip :global(svg) { transform: rotate(180deg); }
  .whead .icon-btn:first-of-type :global(svg) { transform: rotate(0deg); }
  .item { display: flex; gap: 6px; align-items: center; }
  .item .input { flex: 1; min-width: 0; }
  .cover { width: 38px; height: 38px; flex: none; border-radius: 6px; background: var(--db-surface-3); display: grid; place-items: center; cursor: pointer; overflow: hidden; color: var(--db-text-3); }
  .cover img { width: 100%; height: 100%; object-fit: cover; }
  .row { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 12px; }
  .presets { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 8px; margin: 10px 0; }
  .preset { display: flex; flex-direction: column; gap: 2px; text-align: left; padding: 10px; border-radius: var(--db-radius); border: 1px solid var(--db-border); background: var(--db-surface); }
  .preset.on { border-color: var(--db-accent); background: var(--db-accent-soft); }
  .preset small { font-size: 0.75rem; line-height: 1.3; }
  .ok { color: var(--db-ok); }
  .preview { width: 320px; flex: none; position: sticky; top: 0; display: grid; gap: 8px; }
  .label { font-size: 0.6875rem; text-transform: uppercase; letter-spacing: 0.06em; margin-top: 6px; }
  .cardbox { background: var(--db-rail); border: 1px solid var(--db-border); border-radius: var(--db-radius-lg); overflow: hidden; }
  .chat { display: flex; gap: 10px; background: var(--db-bg); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 10px; font-size: 0.9375rem; }
  .cav { width: 36px; height: 36px; border-radius: var(--db-shape-avatar); object-fit: cover; flex: none; display: inline-flex; }
  .cn { font: 600 0.9375rem var(--db-font-name); }
  .tm { font-size: 0.75rem; font-weight: 400; }
  .rows { background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 6px; display: grid; gap: 2px; }
  .mrow { display: flex; align-items: center; gap: 8px; padding: 4px 6px; font-size: 0.9375rem; color: var(--db-text-2); }
  .mrow.voice { padding-left: 10px; font-size: 0.875rem; }
  .mav { display: inline-flex; border-radius: var(--db-shape-avatar); position: relative; z-index: 1; }
  .plated { position: relative; isolation: isolate; border-radius: var(--db-radius-sm); }
  .plated > :global(.nt) { position: relative; z-index: 1; }
  .sw.wide { width: 56px; }
  .mav img { width: 28px; height: 28px; object-fit: cover; }
  .ring img { width: 22px; height: 22px; }
</style>
