<script lang="ts">
  // An app: a page the host installed, shown in a sealed frame (sandbox without same-origin, so it can't
  // touch this client, your keys or storage; the server's CSP blocks its own network access). It runs as an
  // app channel or as an activity in a voice room (`voice`), and talks to Decibel only through this bridge,
  // as the person viewing it:
  //   me · names · feed(name) · list(collection) · add(collection, doc) · open(https url)
  //   state.get · state.set(patch, rev) · now · preview(url) · player.load/play/pause/seek/hide
  // and gets 'theme', 'changed', 'state' and 'player' events. See apps/sdk/decibel-app.js and the
  // developer docs (site/src/pages/developers).
  import { app } from '../lib/state/app.svelte'
  import type { ServerState } from '../lib/state/server.svelte'
  import { openExternal } from '../lib/net/external'
  import Icon from '../lib/icons/Icon.svelte'
  import Explain from './Explain.svelte'
  import AppPlayer from './AppPlayer.svelte'
  import { validId, type PlayerInfo } from '../lib/ytctl'

  let { server, voice = false, channelId, header = true }: { server: ServerState; voice?: boolean; channelId?: number; header?: boolean } = $props()
  let chId = $derived(channelId ?? app.activeChannel[server.hostPort])
  let channel = $derived(server.channels.find((c) => c.id === chId))
  let appId = $derived(voice ? server.voiceApps[chId]?.app : channel?.app)
  let src = $derived(appId ? `${server.baseUrl()}/apps/${encodeURIComponent(appId)}/` : '')
  let frame: HTMLIFrameElement | undefined = $state()
  let calls = 0
  /** What the server says this app may do (embeds, state). */
  let info = $state<{ name?: string; embeds?: string[]; state?: boolean; live?: boolean } | null>(null)
  /** Server clock minus ours (ms), from state.get answers; apps sync playback on server time. */
  let clockSkew = 0
  let player: AppPlayer | undefined = $state()
  let video = $state<{ id: string; start: number; playing: boolean } | null>(null)
  let playerShown = $state(false)

  // The activity's start time: a restarted activity is a fresh instance (new state, new viewers).
  let startedAt = $derived(voice ? server.voiceApps[chId]?.started_at ?? 0 : 0)
  $effect(() => {
    const id = chId, v = voice, a = appId
    startedAt
    info = null; video = null; playerShown = false; viewerList = []
    if (!a) return
    server.conn.request('app.info', { channel_id: id, voice: v }).then((r: any) => {
      if (chId !== id) return
      info = r
      // live apps: tell the server this app is open here (viewers, signals)
      if (r?.live) server.conn.request('app.open', { channel_id: id, voice: v }).then((o: any) => { viewerList = o?.viewers ?? []; post({ event: 'viewers', viewers: [...viewerList] }) }, () => {})
    }, () => {})
    return () => { if (info?.live) server.conn.request('app.close', { channel_id: id, voice: v }).catch(() => {}) }
  })

  /** The look of the client, so apps can match it (and follow theme changes). */
  function theme() {
    const cs = getComputedStyle(document.documentElement)
    const v = (n: string) => cs.getPropertyValue(n).trim()
    return { bg: v('--db-bg'), surface: v('--db-surface'), surface2: v('--db-surface-2'), text: v('--db-text'), text2: v('--db-text-2'), text3: v('--db-text-3'),
      accent: v('--db-accent'), accentText: v('--db-accent-text'), border: v('--db-border'), ok: v('--db-ok'), warn: v('--db-warn'), danger: v('--db-danger'),
      radius: v('--db-radius'), font: v('--db-font-body') || getComputedStyle(document.body).fontFamily, fontName: v('--db-font-name'), fontDisplay: v('--db-font-display') }
  }
  const post = (msg: Record<string, unknown>) => frame?.contentWindow?.postMessage({ decibel: 1, ...msg }, '*')

  /** Bridge version and the calls this client answers. Apps ask with `hello` and adapt (an app newer
   *  than the client gets 'unsupported' for calls it doesn't know, never a silent failure). */
  const BRIDGE = 3
  const CALLS = ['hello', 'me', 'names', 'feed', 'list', 'add', 'open', 'state.get', 'state.set', 'now', 'preview', 'player.load', 'player.play', 'player.pause', 'player.seek', 'player.hide', 'viewers', 'signal', 'log.add', 'log.list', 'log.remove', 'log.clear']
  let viewerList = $state<string[]>([])
  const inst = () => ({ channel_id: chId, voice })

  function needYouTube() {
    if (!info?.embeds?.includes('youtube')) throw { code: 'forbidden', msg: 'This app may not play videos (manifest "embeds": ["youtube"]).' }
  }

  /** A thumbnail as a data: URL (the app's frame may only show images from its own server or data:). */
  async function thumb(url: string): Promise<string | null> {
    if (!/^https:\/\//.test(url)) return null
    try {
      const r = await fetch(server.previewImage(url))
      if (!r.ok) return null
      const b = await r.blob()
      if (b.size > 300_000 || !b.type.startsWith('image/')) return null
      return await new Promise((res) => { const fr = new FileReader(); fr.onload = () => res(String(fr.result)); fr.onerror = () => res(null); fr.readAsDataURL(b) })
    } catch { return null }
  }

  async function handle(call: string, args: any) {
    switch (call) {
      case 'hello': return { bridge: BRIDGE, calls: CALLS, client: __APP_VERSION__ }
      case 'me': return { token: server.token, name: server.displayName(server.token), server: server.server.name, channel: channel?.name ?? '', context: voice ? 'voice' : 'channel' }
      case 'names': {
        const out: Record<string, { name: string; avatar: string | null }> = {}
        for (const t of Object.keys(server.members)) { const p = server.profiles[t]; out[t] = { name: server.displayName(t), avatar: p?.avatar ? server.fileUrl(p.avatar, true) : null } }
        return out
      }
      case 'feed': return server.conn.request('app.feed', { channel_id: chId, feed: String(args?.name ?? '') })
      case 'list': return server.conn.request('app.list', { channel_id: chId, collection: String(args?.collection ?? '') })
      case 'add': return server.conn.request('app.add', { channel_id: chId, collection: String(args?.collection ?? ''), doc: args?.doc ?? {} })
      case 'open': {
        const u = String(args?.url ?? '')
        if (!/^https:\/\//i.test(u)) throw { code: 'bad_request', msg: 'only https links' }
        if (!openExternal(u)) window.open(u, '_blank', 'noopener,noreferrer')
        return true
      }
      case 'state.get': {
        const t0 = Date.now()
        const r: any = await server.conn.request('app.state.get', inst())
        clockSkew = r.now - (t0 + Date.now()) / 2
        return { state: r.state, rev: r.rev, at: r.at }
      }
      case 'state.set': {
        const body: Record<string, unknown> = { ...inst(), patch: args?.patch ?? {} }
        if (typeof args?.rev === 'number') body.rev = args.rev
        return server.conn.request('app.state.set', body)
      }
      case 'now': return Date.now() + clockSkew
      case 'preview': {
        needYouTube()
        const r: any = await server.conn.request('app.preview', { ...inst(), url: String(args?.url ?? '') })
        return { ...r, image: r.image ? await thumb(r.image) : null }
      }
      case 'player.load': {
        needYouTube()
        const id = String(args?.youtube ?? '')
        if (!validId(id)) throw { code: 'bad_request', msg: 'player.load needs { youtube: <11-character video id> }' }
        const start = Math.max(0, Number(args?.start) || 0), playing = !!args?.playing
        playerShown = true
        if (video?.id === id && player) {
          player.seek(start)
          playing ? player.play() : player.pause()
        }
        video = { id, start, playing }
        return true
      }
      case 'player.play': needYouTube(); player?.play(); return true
      case 'player.pause': needYouTube(); player?.pause(); return true
      case 'player.seek': needYouTube(); player?.seek(Number(args?.time) || 0); return true
      case 'player.hide': playerShown = false; video = null; return true
      case 'viewers': return [...viewerList]
      case 'signal': return server.conn.request('app.signal', { ...inst(), data: args?.data ?? null })
      case 'log.add': return server.conn.request('app.log.add', { ...inst(), entry: args?.entry ?? null })
      case 'log.list': return server.conn.request('app.log.list', { ...inst(), after: Number(args?.after) || 0 })
      case 'log.remove': return server.conn.request('app.log.remove', { ...inst(), id: Number(args?.id) || 0 })
      case 'log.clear': return server.conn.request('app.log.clear', inst())
      default: throw { code: 'unsupported', msg: `This version of Decibel (${__APP_VERSION__}) can't do "${call}" yet. Updating Decibel adds it.` }
    }
  }

  // Player events to the app: every change of state at once, the time about twice a second.
  let lastSent = 0, lastState = ''
  function onPlayer(i: PlayerInfo & { error?: number }) {
    const now = Date.now()
    if (i.state === lastState && !i.error && now - lastSent < 450) return
    lastSent = now; lastState = i.state
    post({ event: 'player', player: i })
  }

  $effect(() => {
    function onMsg(e: MessageEvent) {
      if (!frame || e.source !== frame.contentWindow) return // only our frame, never other windows
      const m = e.data
      if (!m || m.decibel !== 1 || typeof m.call !== 'string') return
      if (++calls > 6000) return // a runaway page: stop answering
      handle(m.call, m.args).then((result) => post({ id: m.id, ok: true, result }), (err) => post({ id: m.id, ok: false, error: { code: err?.code ?? 'error', msg: err?.msg ?? err?.message ?? String(err) } }))
    }
    addEventListener('message', onMsg)
    const off = server.conn.on('app.changed', (d: { channel_id: number; collection: string }) => { if (d.channel_id === chId && !voice) post({ event: 'changed', collection: d.collection }) })
    const offState = server.conn.on('app.state', (d: { channel_id: number; voice: boolean; state: unknown; rev: number; by: string; at: number }) => {
      if (d.channel_id === chId && !!d.voice === voice) post({ event: 'state', state: d.state, rev: d.rev, by: d.by, at: d.at, mine: d.by === server.token })
    })
    const mine = (d: { channel_id: number; voice?: boolean }) => d.channel_id === chId && !!d.voice === voice
    const offs = [
      server.conn.on('app.viewers', (d: any) => { if (mine(d)) { viewerList = d.viewers ?? []; post({ event: 'viewers', viewers: [...viewerList] }) } }),
      server.conn.on('app.signal', (d: any) => { if (mine(d)) post({ event: 'signal', data: d.data, by: d.by }) }),
      server.conn.on('app.log', (d: any) => { if (mine(d)) post({ event: 'log', id: d.id, by: d.by, entry: d.entry, at: d.at, mine: d.by === server.token }) }),
      server.conn.on('app.log.removed', (d: any) => { if (mine(d)) post({ event: 'log.removed', id: d.id }) }),
      server.conn.on('app.log.cleared', (d: any) => { if (mine(d)) post({ event: 'log.cleared', by: d.by }) }),
    ]
    const budget = setInterval(() => (calls = 0), 60_000)
    return () => { removeEventListener('message', onMsg); off(); offState(); offs.forEach((f) => f()); clearInterval(budget) }
  })
  // Theme follows the client (Dusk/Dawn, custom themes).
  $effect(() => { app.theme; app.settings.textScale; queueMicrotask(() => post({ event: 'theme', theme: theme() })) })
</script>

{#if header && !voice}
  <header class="top">
    {#if channel}
      <span class="ic"><Icon name="app" size={16} /></span><h1>{channel.name}</h1>
      {#if channel.topic}<span class="topic faint">{channel.topic}</span>{/if}
      <span class="grow"></span>
      <span class="faint small sealed">App channel <Explain topic="apps" size={14} /></span>
    {/if}
  </header>
{/if}
{#if src}
  <div class="body" class:withplayer={playerShown}>
    {#if playerShown}
      <div class="media"><AppPlayer bind:this={player} {video} onInfo={onPlayer} title={info?.name ?? channel?.name ?? ''} /></div>
    {/if}
    <!-- Sealed: scripts and forms only. No same-origin, no top navigation, no popups. -->
    {#key src + ':' + startedAt}
      <iframe bind:this={frame} class="frame" title={info?.name ?? channel?.name ?? 'App'} {src} sandbox="allow-scripts allow-forms" referrerpolicy="no-referrer"
        onload={() => post({ event: 'theme', theme: theme() })}></iframe>
    {/key}
  </div>
{:else}
  <div class="pad muted">This {voice ? 'activity' : "channel's app"} is missing.</div>
{/if}

<style>
  .top { height: 48px; flex: none; display: flex; align-items: center; gap: 8px; padding: 0 16px; border-bottom: 1px solid var(--db-border); color: var(--db-text-2); }
  .ic { display: grid; place-items: center; color: var(--db-accent); }
  h1 { font: 600 1.0625rem var(--db-font-display); margin: 0; color: var(--db-text); }
  .topic { font-size: 0.875rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding-left: 10px; border-left: 1px solid var(--db-border); }
  .grow { flex: 1; }
  .small { font-size: 0.75rem; }
  .sealed { display: inline-flex; align-items: center; gap: 2px; }
  .body { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .media { flex: 0 1 auto; max-height: 62%; display: flex; justify-content: center; padding: 12px 12px 0; background: var(--db-bg); }
  .media :global(.wrap) { max-width: calc((62vh) * 16 / 9); }
  .frame { flex: 1; min-height: 120px; width: 100%; border: 0; background: var(--db-bg); display: block; }
  .pad { padding: 24px; }
</style>
