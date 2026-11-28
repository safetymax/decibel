<script lang="ts">
  // One screen share in the voice room: the video (browser) or canvas (desktop app), with its stats.
  import type { ServerState } from '../lib/state/server.svelte'
  import { screen } from '../lib/voice/screen.svelte'
  import { voice } from '../lib/voice/voice.svelte'
  import type { ShareStats, StreamView } from '../lib/voice/screen-engine'
  import Icon from '../lib/icons/Icon.svelte'
  import { onDestroy } from 'svelte'
  import { ClipRecorder, CLIP_SECONDS } from '../lib/clipbuffer'
  import { saveLocal } from '../lib/net/desktop'

  let { server, token, quality = '', big = false, self = false }: { server: ServerState; token: string; quality?: string; big?: boolean; self?: boolean } = $props()
  // self: my own share, shown from the local capture (no network).
  let view = $derived(self ? screen.localView() : screen.watching[token] ?? null)
  let box: HTMLDivElement
  let stats = $state<ShareStats>({})
  $effect(() => {
    const t = token
    const id = setInterval(async () => (stats = self ? screen.myStats : await screen.watchStats(t)), 1500)
    return () => clearInterval(id)
  })
  // sound: only remote streams play it (my own preview stays muted: I'd hear myself twice)
  let mediaSound = $state(false)
  // desktop app (canvas view): the sound plays in the native voice mixer when the sharer sends it
  let sharesAudio = $derived(!!server.voice[voice.channelId ?? 0]?.find((p) => p.token === token)?.share_audio)
  let hasSound = $derived(view?.kind === 'canvas' ? !self && sharesAudio && !!screen.engine?.setStreamVolume : mediaSound)
  $effect(() => { if (view?.kind === 'canvas' && hasSound) screen.engine?.setStreamVolume?.(token, muted ? 0 : vol) })
  let muted = $derived(self || !!screen.muted[token])
  let vol = $derived(screen.volume[token] ?? 1)
  let vid = $state<HTMLVideoElement | null>(null)
  let cv = $state<HTMLCanvasElement | null>(null)
  // Clips: only when the sharer allows it; recording runs only after "Keep clips", on this device only.
  let allowsClips = $derived(!self && !!server.voice[voice.channelId ?? 0]?.find((p) => p.token === token)?.share_clips)
  let clipper: ClipRecorder | null = null
  let keeping = $state(false)
  let clipMsg = $state('')
  function keepClips(e: Event) {
    e.stopPropagation()
    if (keeping) { clipper?.stop(); clipper = null; keeping = false; return }
    const s = view?.kind === 'media' ? view.stream : (cv as any)?.captureStream?.(30) as MediaStream | undefined
    if (!s) { clipMsg = 'Clips need a stream that is showing.'; return }
    clipper = new ClipRecorder(); clipper.start(s); keeping = true; clipMsg = ''
  }
  async function saveClip(e: Event) {
    e.stopPropagation()
    const blob = await clipper?.clip()
    if (!blob) return
    const name = `Decibel clip ${server.displayName(token)} ${new Date().toISOString().slice(0, 19).replace(/[T:]/g, '-')}.webm`
    try {
      const where = await saveLocal(name, blob.type, new Uint8Array(await blob.arrayBuffer()))
      clipMsg = where ? 'Saved to ' + where : 'Saved'
      server.conn.request('clip.saved', { kind: 'screen', of: token }).catch(() => {})
    } catch (x: any) { clipMsg = 'Could not save: ' + (x?.message ?? x) }
    setTimeout(() => (clipMsg = ''), 4000)
  }
  $effect(() => { if (!allowsClips && keeping) { clipper?.stop(); clipper = null; keeping = false } })
  onDestroy(() => clipper?.stop())
  $effect(() => { if (vid) { vid.muted = muted; vid.volume = vol } })
  function media(el: HTMLVideoElement, v: StreamView) {
    const set = (n: StreamView) => {
      if (n.kind !== 'media') return
      mediaSound = !self && n.stream.getAudioTracks().length > 0
      if (el.srcObject !== n.stream) { el.srcObject = n.stream; el.play().catch(() => {}) }
    }
    set(v)
    return { update: set, destroy() { el.srcObject = null } }
  }
  function canvas(el: HTMLCanvasElement, v: StreamView) {
    let off = v.kind === 'canvas' ? v.attach(el) : () => {}
    return { update(n: StreamView) { off(); off = n.kind === 'canvas' ? n.attach(el) : () => {} }, destroy() { off() } }
  }
  function fullscreen(e: Event) { e.stopPropagation(); if (document.fullscreenElement) document.exitFullscreen(); else box?.requestFullscreen().catch(() => {}) }
</script>

<div class="tile stream" class:big bind:this={box} role="group" aria-label={`${server.displayName(token)}'s screen`}>
  {#if !view}
    <p class="wait">Connecting to the stream…</p>
  {:else if view.kind === 'media'}
    <video bind:this={vid} use:media={view} autoplay playsinline muted></video>
  {:else}
    <canvas bind:this={cv} use:canvas={view}></canvas>
  {/if}
  {#if self}<span class="pv">Preview: what others see</span>{/if}
  {#if clipMsg}<span class="clipmsg" role="status">{clipMsg}</span>{:else if keeping}<span class="clipmsg" role="status">Keeping clips</span>{/if}
  <div class="bar">
    <span class="live">Live</span><b>{self ? 'Your screen' : server.displayName(token)}</b>
    <span class="num">{quality}{#if stats.width} · {stats.width}×{stats.height} · {stats.fps ?? 0} fps{/if}{#if stats.kbps} · {Math.round(stats.kbps / 100) / 10} Mbit/s{/if}{#if self && stats.limit} · {stats.limit === 'bandwidth' ? 'limited by your upload' : stats.limit === 'cpu' ? 'limited by your computer' : 'limited'}{/if}</span>
    <span class="grow"></span>
    <button class="ib" title={big ? 'Show all tiles' : 'Focus this stream'} aria-label={big ? 'Show all tiles' : 'Focus this stream'} onclick={(e) => { e.stopPropagation(); screen.stage = big ? null : token }}><Icon name={big ? 'list' : 'expand'} size={15} /></button>
    {#if hasSound}
      <button class="ib" title={muted ? 'Turn the stream sound on' : 'Mute the stream'} aria-label={muted ? 'Turn the stream sound on' : 'Mute the stream'} aria-pressed={muted} onclick={(e) => { e.stopPropagation(); screen.muted = { ...screen.muted, [token]: !screen.muted[token] } }}><Icon name={muted ? 'speaker-off' : 'speaker'} size={15} /></button>
      <input class="vol" type="range" min="0" max="1" step="0.05" value={vol} aria-label="Stream volume" onclick={(e) => e.stopPropagation()} oninput={(e) => (screen.volume = { ...screen.volume, [token]: Number((e.target as HTMLInputElement).value) })} />
    {/if}
    {#if allowsClips}
      <button class="ib" class:on={keeping} title={keeping ? 'Stop keeping clips' : `Keep clips (records the last ${CLIP_SECONDS} s on this computer)`} aria-label={keeping ? 'Stop keeping clips' : 'Keep clips'} aria-pressed={keeping} onclick={keepClips}><Icon name="scissors" size={15} /></button>
      {#if keeping}<button class="ib wide" title={`Save the last ${CLIP_SECONDS} seconds`} aria-label={`Save the last ${CLIP_SECONDS} seconds`} onclick={saveClip}>Save clip</button>{/if}
    {/if}
    <button class="ib" title="Fullscreen" aria-label="Fullscreen" onclick={fullscreen}><Icon name="screen" size={15} /></button>
    {#if self}
      <button class="ib" title="Hide my preview (others still see your stream)" aria-label="Hide my preview" onclick={(e) => { e.stopPropagation(); screen.preview = false; if (screen.stage === token) screen.stage = null }}><Icon name="eye" size={15} /></button>
      <button class="ib stop" title="Stop sharing" aria-label="Stop sharing your screen" onclick={(e) => { e.stopPropagation(); screen.stopShare() }}><Icon name="screen-off" size={15} /></button>
    {:else}
      <button class="ib" title="Stop watching" aria-label={`Stop watching ${server.displayName(token)}`} onclick={(e) => { e.stopPropagation(); screen.unwatch(token) }}><Icon name="x" size={15} /></button>
    {/if}
  </div>
</div>

<style>
  .tile { position: relative; background: #000; border-radius: var(--db-radius); overflow: hidden; display: grid; place-items: center; min-height: 0; min-width: 0; }
  video, canvas { width: 100%; height: 100%; object-fit: contain; display: block; }
  .wait { color: #bbb; font-size: 0.875rem; }
  .bar { position: absolute; left: 0; right: 0; bottom: 0; display: flex; align-items: center; gap: 6px; padding: 6px 8px; background: linear-gradient(transparent, rgba(0, 0, 0, 0.7)); color: #fff; font-size: 0.8125rem; opacity: 0; transition: opacity var(--db-transition); }
  .tile:hover .bar, .tile:focus-within .bar { opacity: 1; }
  .live { font-size: 0.625rem; font-weight: 700; text-transform: uppercase; padding: 1px 5px; border-radius: 4px; background: var(--db-accent); color: var(--db-bg); }
  .num { opacity: 0.8; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .grow { flex: 1; }
  .ib { border: 0; background: rgba(255, 255, 255, 0.12); color: #fff; border-radius: 6px; width: 28px; height: 26px; display: grid; place-items: center; }
  .ib:hover { background: rgba(255, 255, 255, 0.25); }
  .ib.stop:hover { background: var(--db-danger); }
  .ib.on { background: var(--db-accent); color: var(--db-bg); }
  .ib.wide { width: auto; padding: 0 8px; font-size: 0.75rem; font-weight: 600; }
  .clipmsg { position: absolute; top: 8px; right: 8px; font-size: 0.75rem; padding: 3px 8px; border-radius: 4px; background: rgba(0,0,0,.7); color: #fff; }
  .vol { width: 72px; accent-color: var(--db-accent); }
  .pv { position: absolute; top: 8px; left: 8px; font-size: 0.6875rem; padding: 2px 6px; border-radius: 4px; background: rgba(0, 0, 0, 0.6); color: #ddd; }
</style>
