<script lang="ts">
  // The video player the client draws for an app that may play YouTube (manifest "embeds": ["youtube"]).
  // The app can't host the player itself (its sealed frame breaks YouTube's player), so it asks over the
  // bridge (player.load/play/pause/seek/hide) and gets 'player' events. Nothing loads from YouTube until the
  // viewer agreed once ("Watch here"); then the youtube-nocookie player is driven by postMessage.
  import { app } from '../lib/state/app.svelte'
  import { openExternal } from '../lib/net/external'
  import Icon from '../lib/icons/Icon.svelte'
  import { defaultYouTubeMode } from '../lib/youtube'
  import { LISTEN, YT_ORIGIN, clampVolume, command, playerUrl, readMessage, volumeCommands, type PlayerInfo } from '../lib/ytctl'
  import { ytRelay, relayUrl } from '../lib/ytrelay'

  let { video, onInfo, title = '' }: { video: { id: string; start: number; playing: boolean } | null; onInfo: (i: PlayerInfo & { error?: number }) => void; title?: string } = $props()

  let frame: HTMLIFrameElement | undefined = $state()
  let ready = false
  let queue: string[] = []
  let info: PlayerInfo = { state: 'idle', time: 0, duration: 0, video: '' }
  let firstId = $state('')
  let loadedId = ''
  let agreed = $derived(!!app.settings.appVideos)
  /** Desktop app: the player runs inside the local relay page (YouTube needs a real Referer). */
  let relay = $state<string | null | undefined>(undefined)
  ytRelay().then((r) => (relay = r))
  let target = $derived(relay ?? YT_ORIGIN)
  /** YouTube refused this video (embedding off, private, or this app's player can't): offer the browser. */
  let failed = $state(0)
  const linuxApp = defaultYouTubeMode() === 'browser'
  function openOnYouTube() {
    if (!video) return
    const u = `https://www.youtube.com/watch?v=${video.id}`
    if (!openExternal(u)) window.open(u, '_blank', 'noopener,noreferrer')
  }

  function send(msg: string) {
    if (!frame?.contentWindow) return
    if (!ready) { queue.push(msg); return }
    frame.contentWindow.postMessage(msg, target)
  }
  export function play() { send(command('playVideo')) }
  export function pause() { send(command('pauseVideo')) }
  export function seek(sec: number) { send(command('seekTo', [Math.max(0, sec), true])) }
  export function load(id: string, start: number, playing: boolean) {
    failed = 0
    if (!firstId) { firstId = id; loadedId = id; pendingStart = { start, playing }; return }
    loadedId = id
    send(command(playing ? 'loadVideoById' : 'cueVideoById', [{ videoId: id, startSeconds: Math.max(0, start) }]))
  }
  let pendingStart: { start: number; playing: boolean } | null = null

  // Volume: each viewer's own (not shared with the others), remembered on this device.
  let volume = $derived(clampVolume(app.settings.appVideoVolume ?? 100))
  let muted = $derived(!!app.settings.appVideoMuted)
  let sentVol = ''
  let sentAt = 0
  function applyVolume() {
    const key = `${volume}/${muted}`
    if (!ready || key === sentVol) return
    sentVol = key
    sentAt = Date.now()
    for (const m of volumeCommands(volume, muted)) send(m)
  }
  function setVolume(v: number) {
    app.set('appVideoVolume', clampVolume(v))
    if (v > 0 && muted) app.set('appVideoMuted', false)
  }
  $effect(() => { void volume; void muted; applyVolume() })
  /** The viewer moved YouTube's own slider: follow it, so the two never disagree. */
  function fromPlayer(i: PlayerInfo) {
    // right after we set it, the player may still report the old volume
    if (!sentVol || i.volume === undefined || Date.now() - sentAt < 1500) return
    const v = i.volume, m = !!i.muted
    if (`${v}/${m}` === sentVol || (m && muted)) return
    if (Math.abs(v - volume) < 1 && m === muted) return
    sentVol = `${v}/${m}`
    app.set('appVideoVolume', v)
    app.set('appVideoMuted', m)
  }

  // Follow the video the app asked for.
  $effect(() => {
    const v = video
    if (!v || !agreed) return
    if (v.id !== loadedId) load(v.id, v.start, v.playing)
  })

  $effect(() => {
    if (!frame) return
    let poke: ReturnType<typeof setInterval> | undefined
    const onMsg = (e: MessageEvent) => {
      if (e.origin !== target || e.source !== frame?.contentWindow) return
      const r = readMessage(e.data, info)
      if (!r) return
      if (!ready && (r.ready || e.data.includes('infoDelivery'))) {
        ready = true
        clearInterval(poke)
        for (const m of queue.splice(0)) frame.contentWindow?.postMessage(m, target)
        if (pendingStart) {
          if (pendingStart.start > 0) seek(pendingStart.start)
          if (pendingStart.playing) play()
          pendingStart = null
        }
        sentVol = ''
        applyVolume()
      }
      info = r.info
      fromPlayer(info)
      if (r.error) failed = r.error
      else if (info.state === 'playing') failed = 0
      onInfo(r.error ? { ...info, error: r.error } : info)
    }
    addEventListener('message', onMsg)
    const onLoad = () => {
      clearInterval(poke)
      poke = setInterval(() => frame?.contentWindow?.postMessage(LISTEN, target), 400)
    }
    frame.addEventListener('load', onLoad)
    return () => { removeEventListener('message', onMsg); frame?.removeEventListener('load', onLoad); clearInterval(poke) }
  })
</script>

<div class="wrap">
<div class="player" data-testid="app-player">
  {#if !agreed}
    <div class="gate">
      <Icon name="play" size={28} />
      <p><b>{title || 'This app'} plays YouTube videos.</b>{#if linuxApp}<br /><span class="faint">The Linux app may not be able to play them; if the video stays black, open it on YouTube.</span>{/if}<br /><span class="faint">They play from youtube-nocookie.com; nothing loads from YouTube until you agree. Decibel remembers your choice (Settings &gt; Privacy).</span></p>
      <div class="row">
        <button class="btn primary" data-testid="watch-here" onclick={() => app.set('appVideos', true)}>Watch here</button>
        {#if video}<button class="btn" onclick={openOnYouTube}>Open on YouTube</button>{/if}
      </div>
    </div>
  {:else if firstId && relay !== undefined}
    {#if failed}
      <div class="gate fail" data-testid="player-failed">
        <p><b>This video can't play here.</b><br /><span class="faint">{failed === 101 || failed === 150 ? 'Its owner turned off playing it outside YouTube.' : failed === 100 ? 'It was removed or made private.' : `YouTube said no (code ${failed}).`} The others keep watching; skip it or open it on YouTube.</span></p>
        <button class="btn" onclick={openOnYouTube}>Open on YouTube</button>
      </div>
    {/if}
    <iframe bind:this={frame} title="Video" src={relay ? relayUrl(relay, firstId) : playerUrl(firstId, location.origin)} allow="autoplay; encrypted-media; picture-in-picture; fullscreen" allowfullscreen referrerpolicy="strict-origin-when-cross-origin"></iframe>
  {:else}
    <div class="gate faint"><Icon name="play" size={28} /><p>Nothing playing yet.</p></div>
  {/if}
</div>
{#if agreed && firstId && relay !== undefined}
  <div class="vol" data-testid="player-volume">
      <span class="faint lbl">Your volume</span>
      <button class="vbtn" title={muted ? 'Unmute' : 'Mute'} aria-label={muted ? 'Unmute video' : 'Mute video'} aria-pressed={muted} onclick={() => app.set('appVideoMuted', !muted)}><Icon name={muted || volume === 0 ? 'speaker-off' : 'speaker'} size={16} /></button>
      <input type="range" min="0" max="100" step="1" value={muted ? 0 : volume} aria-label="Video volume (only for you)" title="Video volume, only for you: {muted ? 0 : volume}%" oninput={(e) => setVolume(+e.currentTarget.value)} />
  </div>
{/if}
</div>

<style>
  .player { position: relative; width: 100%; aspect-ratio: 16 / 9; max-height: 100%; background: #000; border-radius: var(--db-radius); overflow: hidden; }
  iframe { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; }
  .gate { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; padding: 20px; text-align: center; background: var(--db-surface-2); color: var(--db-text-2); }
  .gate p { margin: 0; max-width: 440px; font-size: 0.875rem; }
  .row { display: flex; gap: 8px; }
  .wrap { width: 100%; display: flex; flex-direction: column; gap: 6px; min-height: 0; }
  .vol { display: flex; align-items: center; justify-content: flex-end; gap: 6px; color: var(--db-text-2); font-size: 0.8125rem; }
  .lbl { margin-right: 2px; }
  .vbtn { display: grid; place-items: center; width: 26px; height: 26px; border: 0; border-radius: 50%; background: transparent; color: inherit; cursor: pointer; }
  .vbtn:hover { background: var(--db-surface-2); color: var(--db-text); }
  .vol input { width: 120px; accent-color: var(--db-accent); }
  .gate.fail { z-index: 1; background: color-mix(in srgb, var(--db-surface-2) 94%, transparent); }
</style>
