// Screen share state: my share (one at a time), the streams I watch, and which one is on stage.
// Belongs to the voice call: leaving voice ends both. See docs/superpowers/specs/2026-11-25-decibel-m2b-screen-share-design.md.
import { voice } from './voice.svelte'
import { BrowserScreenEngine, type Quality, type ScreenEngine, type ShareStats, type StreamView } from './screen-engine'
import type { ServerState } from '../state/server.svelte'
import type { NativeShare, ShareSource } from './share-native'

let nativeFactory: (() => ScreenEngine) | null = null
let nativeCanShare = false
let nativePicker = false
let nativeSound = false
/** Linux app: the sound comes from one app the sharer picks ('Sound from'), not from a system dialog. */
let nativeSoundApps = false
/** The desktop app registers its engine. picker = it captures natively, so our SharePicker chooses the source. */
export function setNativeScreenEngine(f: typeof nativeFactory, o: { canShare: boolean; picker?: boolean; sound?: boolean; soundApps?: boolean }) { nativeFactory = f; nativeCanShare = o.canShare; nativePicker = !!o.picker; nativeSound = !!o.sound; nativeSoundApps = !!o.soundApps }

function loadSound() { try { return localStorage.getItem('decibel.shareSound') === '1' } catch { return false } }

class ScreenState {
  /** My share's quality while I share. */
  sharing = $state<Quality | null>(null)
  starting = $state(false)
  /** Streams I asked for (token -> what to show, null while it connects). */
  watching = $state<Record<string, StreamView | null>>({})
  /** The voice room (the main area shows the call instead of the chat). */
  room = $state(false)
  /** The stream in focus in the room (null = all tiles the same size). */
  stage = $state<string | null>(null)
  error = $state('')
  /** Share the sound of what I share (remembered on this device). */
  sound = $state(loadSound())
  /** Let watchers save clips of my share (asked each time, off by default). */
  clipsOk = $state(false)
  /** "Bob saved a clip of your screen": shown for a few seconds in the voice room. */
  clipNote = $state('')
  /** Per watched stream: muted, and volume 0..1 (this device only). */
  muted = $state<Record<string, boolean>>({})
  volume = $state<Record<string, number>>({})
  myStats = $state<ShareStats>({})
  log = $state<string[]>([])

  private engine: ScreenEngine | null = null
  private server: ServerState | null = null
  private off: (() => void)[] = []
  private answers: Promise<void> = Promise.resolve()
  private statsTimer: ReturnType<typeof setInterval> | null = null

  constructor() { voice.onStop(() => this.reset()) }

  private note(s: string) { this.log = [...this.log.slice(-40), `${new Date().toLocaleTimeString()} ${s}`] }

  /** This device can share / watch (browser WebRTC, or the desktop app's native engine once it exists). */
  get canShare() { return nativeFactory ? nativeCanShare : typeof RTCPeerConnection !== 'undefined' && !!navigator.mediaDevices?.getDisplayMedia }
  get canWatch() { return !!nativeFactory || typeof RTCPeerConnection !== 'undefined' }
  /** Why not, in plain words (shown as a tooltip). */
  get unsupported() { return nativeFactory ? 'This app cannot share screens on this computer.' : 'This browser cannot share or show screens.' }
  /** Our own source picker (desktop app) instead of the browser's. */
  get ownPicker() { return nativePicker }
  /** This device can send and play share sound (browser engine; the desktop app's own capture not yet). */
  get canSound() { return !nativeFactory || nativeSound }
  /** Sound is picked per app in our picker (Linux) instead of in the system's share dialog (Windows, browser). */
  get soundApps() { return !!nativeFactory && nativeSoundApps }
  setSound(on: boolean) { this.sound = on; try { localStorage.setItem('decibel.shareSound', on ? '1' : '0') } catch { /* private mode */ } }

  /** Can I share here? (voice connected, server allows it) */
  get available() { return voice.status === 'connected' && !!voice.server?.screenShare }

  /** Engine for this device, bound to the current voice server. */
  private ensure(): ScreenEngine {
    const server = voice.server!
    if (this.engine && this.server === server) return this.engine
    const room = this.room
    this.reset()
    this.room = room
    this.server = server
    const eng = nativeFactory?.() ?? new BrowserScreenEngine()
    this.engine = eng
    eng.onShareEnded(() => {
      const why = (eng as { native?: NativeShare }).native?.endedWhy
      this.note('source ended' + (why ? ': ' + why : ''))
      if (why && this.sharing) this.error = why
      this.stopShare()
    })
    eng.onStream((tok, view) => {
      if (!(tok in this.watching)) return
      this.watching = { ...this.watching, [tok]: view }
    })
    this.off = [
      server.conn.on('voice.screen.offer', ({ sdp }) => {
        this.note('watch offer')
        this.answers = this.answers.then(async () => {
          try { const ans = await eng.answerWatch(sdp); if (eng === this.engine) await server.conn.request('voice.screen.answer', { kind: 'sub', sdp: ans }) }
          catch (e: any) { this.note('watch answer failed: ' + (e?.msg ?? e?.message ?? e)) }
        })
      }),
      server.conn.on('clip.saved', ({ by, kind, of }: { by: string; kind: string; of?: string }) => {
        if (by === server.token) return
        const who = server.displayName(by)
        this.clipNote = kind === 'voice' ? `${who} saved a clip of the voice channel` : of === server.token ? `${who} saved a clip of your screen` : `${who} saved a clip of ${server.displayName(of ?? '')}'s screen`
        setTimeout(() => (this.clipNote = ''), 6000)
      }),
      server.conn.on('voice.screen.closed', () => { this.note('watch connection closed'); eng.closeWatch(); this.watching = {}; this.stage = null }),
      // Someone stopped sharing: drop their stream here too.
      server.conn.on('voice.update', ({ channel_id, participants }) => {
        if (channel_id !== voice.channelId) return
        const live = new Set((participants as { token: string; sharing?: boolean }[]).filter((p) => p.sharing).map((p) => p.token))
        for (const t of Object.keys(this.watching)) if (!live.has(t)) this.drop(t)
        // The server ended my share (voice reconnected, permission lost): stop capturing too.
        if (this.sharing && !live.has(server.token)) { this.note('share ended by the server'); this.engine?.stopShare(); this.sharing = null; this.myStats = {} }
      }),
    ]
    return eng
  }

  /** soundApp (Linux app): the app whose sound goes along; without one, no sound. */
  async share(q: Quality, source?: ShareSource, soundApp?: string | null) {
    if (!this.available || this.starting) return
    if (!this.canShare) { this.error = this.unsupported; return }
    this.error = ''
    this.starting = true
    const server = voice.server!
    const eng = this.ensure()
    const nat = (eng as { native?: NativeShare }).native
    if (nat) { nat.source = source ?? null; nat.soundApp = soundApp ?? null }
    try {
      const sound = this.sound && eng.canSound && (!this.soundApps || !!soundApp)
      const r = await server.conn.request<{ sdp: string; max_kbps: number }>('voice.screen.start', { quality: q, ...(sound ? { audio: true } : {}), ...(this.clipsOk ? { clips: true } : {}) })
      let ans: string
      try { ans = await eng.share(r.sdp, q, r.max_kbps, sound) } catch (e: any) {
        await server.conn.request('voice.screen.stop', {}).catch(() => {})
        throw e?.name === 'NotAllowedError' ? { message: '' } : e // the user cancelled the picker: no error
      }
      await server.conn.request('voice.screen.answer', { kind: 'pub', sdp: ans })
      this.sharing = q
      this.note('sharing ' + q)
      this.startStats()
    } catch (e: any) {
      this.error = e?.msg ?? e?.message ?? String(e)
      this.note('share failed: ' + this.error)
    } finally { this.starting = false }
  }

  stopShare() {
    this.engine?.stopShare()
    if (this.sharing) voice.server?.conn.request('voice.screen.stop', {}).catch(() => {})
    this.sharing = null
    this.myStats = {}
  }

  /** Start watching someone (focus = put them big in the room). */
  async watch(token: string, focus = true) {
    if (voice.status !== 'connected') return
    if (!this.canWatch) { this.error = this.unsupported; return }
    this.ensure() // may reset state when the voice server changed: before setting the stage
    this.room = true
    if (focus) this.stage = token
    if (token in this.watching) return
    this.watching = { ...this.watching, [token]: null }
    try { await voice.server!.conn.request('voice.screen.watch', { token, ...(this.engine?.canSound ? { audio: true } : {}) }) } catch (e: any) {
      this.error = e?.msg ?? String(e)
      this.drop(token)
    }
  }

  unwatch(token: string) {
    voice.server?.conn.request('voice.screen.unwatch', { token }).catch(() => {})
    this.drop(token)
  }

  private drop(token: string) {
    const { [token]: _, ...rest } = this.watching
    this.watching = rest
    if (this.stage === token) this.stage = null
  }

  get hasNativeVolume() { return !!this.engine?.setStreamVolume }
  setNativeVolume(token: string, value: number) { this.engine?.setStreamVolume?.(token, value) }

  watchStats(token: string) { return this.engine?.watchStats(token) ?? Promise.resolve({}) }
  /** Show my own stream in the voice room (local preview). */
  preview = $state(true)
  localView() { return this.sharing ? this.engine?.localView() ?? null : null }

  private startStats() {
    if (this.statsTimer) clearInterval(this.statsTimer)
    this.statsTimer = setInterval(async () => {
      if (!this.sharing || !this.engine) return
      this.myStats = await this.engine.shareStats()
    }, 2000)
  }

  /** Voice ended or switched servers. */
  reset() {
    this.off.forEach((f) => f()); this.off = []
    this.engine?.close(); this.engine = null
    this.server = null
    this.sharing = null; this.watching = {}; this.stage = null; this.myStats = {}; this.room = false
    if (this.statsTimer) clearInterval(this.statsTimer)
    this.statsTimer = null
  }

  debug() { return { room: this.room, sharing: this.sharing, watching: Object.keys(this.watching), stage: this.stage, engine: this.engine?.kind ?? 'none', myStats: this.myStats, log: this.log.slice(-10) } }
}

export const screen = new ScreenState()
if (typeof window !== 'undefined') (window as any).decibelScreen = screen
