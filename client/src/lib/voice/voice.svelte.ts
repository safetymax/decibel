import type { ServerState } from '../state/server.svelte'
import { soundPlayer } from '../soundboard'
import { DEFAULT_ENGINE, effectiveBitrate, clampInputGain, type EngineOptions, type EngineStats, type GateMode, type VoiceEngine } from './engine'
import { BrowserEngine } from './browser'
import { matches, parseBinding } from './gate'
import { softCue } from './sounds'

export interface VoiceSettings extends EngineOptions {
  /** My voice may be in other people's voice clips (off by default; relayed as voice_clips). */
  allowVoiceClips?: boolean
  inputMode: 'vad' | 'ptt'
  pttKey: string
  /** Release delay so the last syllable gets through. */
  pttReleaseMs: number
  vadThresholdDb: number
  sounds: boolean
  /** Soundboard sounds others play: 0 = off, up to 1. Each listener chooses; quiet by default. */
  soundboardVolume: number
  /** Desktop: small always-on-top overlay with who is in my voice channel (for games). */
  overlay?: boolean
  overlayCorner?: 'top-left' | 'top-right' | 'bottom-left' | 'bottom-right'
  /** Per-person volume by account token, 0..2. */
  volumes: Record<string, number>
}

export const DEFAULT_VOICE: VoiceSettings = {
  ...DEFAULT_ENGINE, inputMode: 'vad', pttKey: 'Backquote', pttReleaseMs: 200, vadThresholdDb: -50, sounds: true, soundboardVolume: 0.5, volumes: {},
}

export interface Participant { token: string; muted: boolean; deafened: boolean; server_muted: boolean; server_deafened: boolean; speaking: boolean; joined_at: number; sharing?: boolean; share_quality?: string; share_audio?: boolean; net?: 'weak' | 'bad'; /** stage: in the audience / hand raised */ listener?: boolean; hand?: boolean; /** clips: watchers may clip this share / voice may be in voice clips */ share_clips?: boolean; voice_clips?: boolean; /** a bot's pinned message (music bot: now playing) */ card?: number }

export type NetQuality = 'good' | 'weak' | 'bad'
/** Rough connection quality from the engine's numbers (also used for the ping colour in the voice bar). */
export function netQuality(rttMs: number | undefined, lossPct = 0): NetQuality | '' {
  if (rttMs === undefined) return ''
  return rttMs > 250 || lossPct > 5 ? 'bad' : rttMs > 120 || lossPct > 1 ? 'weak' : 'good'
}

/** Smooths the bucket before telling the room: a change is reported after it held for two samples (4 s). */
export class NetReporter {
  sent: NetQuality = 'good'
  private cand: NetQuality = 'good'
  private n = 0
  /** Returns the bucket to send now, or null. */
  feed(q: NetQuality | ''): NetQuality | null {
    if (!q) return null
    if (q !== this.cand) { this.cand = q; this.n = 1 } else this.n++
    if (this.cand !== this.sent && this.n >= 2) { this.sent = this.cand; return this.sent }
    return null
  }
  reset() { this.sent = 'good'; this.cand = 'good'; this.n = 0 }
}

export type VoiceStatus = 'idle' | 'connecting' | 'connected' | 'reconnecting' | 'failed'

/** Factory for the native engine; set by the desktop bridge at startup (null in the browser). */
let nativeFactory: ((o: EngineOptions) => VoiceEngine) | null = null
export function setNativeEngine(f: typeof nativeFactory) { nativeFactory = f }
/** True in the desktop app's native voice engine (its device names aren't webview device ids). */
export function usesNativeEngine() { return nativeFactory !== null }

/** The one active voice connection (across all servers), like a phone call. */
export class VoiceState {
  status = $state<VoiceStatus>('idle')
  server = $state<ServerState | null>(null)
  channelId = $state(0)
  muted = $state(false)
  deafened = $state(false)
  transmitting = $state(false)
  level = $state(-100)
  error = $state('')
  stats = $state<EngineStats>({})
  pttHeld = $state(false)
  settings = $state<VoiceSettings>({ ...DEFAULT_VOICE })
  /** Debug: recent signaling events. */
  log = $state<string[]>([])

  private engine: VoiceEngine | null = null
  private offers: Promise<void> = Promise.resolve()
  private off: (() => void)[] = []
  private statsTimer: ReturnType<typeof setInterval> | null = null
  private net = new NetReporter()
  private pttTimer: ReturnType<typeof setTimeout> | null = null
  private saveFn: (s: VoiceSettings) => void = () => {}
  private globalPtt: { register(key: string, fn: (down: boolean) => void): Promise<boolean>; unregister(): Promise<void> } | null = null
  globalPttActive = $state(false)

  init(saved: Partial<VoiceSettings> | undefined, save: (s: VoiceSettings) => void) {
    this.settings = { ...DEFAULT_VOICE, ...(saved ?? {}), volumes: { ...(saved?.volumes ?? {}) } }
    this.saveFn = save
    if (typeof window !== 'undefined') {
      window.addEventListener('keydown', (e) => this.key(e, true))
      window.addEventListener('keyup', (e) => this.key(e, false))
      window.addEventListener('blur', () => { if (!this.globalPttActive) this.setPtt(false) })
    }
  }

  setGlobalPtt(g: VoiceState['globalPtt']) { this.globalPtt = g; this.syncGlobalPtt() }

  private async syncGlobalPtt() {
    if (!this.globalPtt) return
    await this.globalPtt.unregister().catch(() => {})
    this.globalPttActive = false
    if (this.status !== 'idle' && this.settings.inputMode === 'ptt' && this.settings.pttKey) {
      this.globalPttActive = await this.globalPtt.register(this.settings.pttKey, (down) => this.setPtt(down)).catch(() => false)
    }
  }

  private note(s: string) { this.log = [...this.log.slice(-60), `${new Date().toLocaleTimeString()} ${s}`] }

  private key(e: KeyboardEvent, down: boolean) {
    if (this.status === 'idle' || this.settings.inputMode !== 'ptt' || this.globalPttActive) return
    if (!matches(parseBinding(this.settings.pttKey), e) && !(this.pttHeld && !down && e.code === parseBinding(this.settings.pttKey)?.code)) return
    const t = e.target as HTMLElement | null
    if (down && t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable) && !/^F\d+$|Backquote/.test(e.code) && !e.altKey && !e.ctrlKey) return
    if (e.repeat) return
    this.setPtt(down)
  }

  setPtt(down: boolean) {
    if (this.pttTimer) { clearTimeout(this.pttTimer); this.pttTimer = null }
    if (down) { this.pttHeld = true; this.applyTransmit(); return }
    this.pttTimer = setTimeout(() => { this.pttHeld = false; this.applyTransmit() }, this.settings.pttReleaseMs)
  }

  /** How the engine should gate our audio right now. Voice activity is decided inside the engine
   *  (per 10 ms frame with look-ahead), so word starts aren't cut off by the round trip through here. */
  private wantGate(): GateMode {
    if (this.muted || this.deafened || this.status !== 'connected') return 'closed'
    if (this.me()?.server_muted) return 'closed'
    if (this.settings.inputMode === 'ptt') return this.pttHeld ? 'open' : 'closed'
    return 'vad'
  }

  private lastGate: string = ''
  private applyTransmit() {
    const mode = this.wantGate()
    const key = mode + '|' + this.settings.vadThresholdDb
    if (key !== this.lastGate) {
      this.lastGate = key
      this.engine?.setGate(mode, this.settings.vadThresholdDb)
      if (mode !== 'vad') this.transmitting = mode === 'open'
    }
  }

  me(): Participant | undefined {
    return this.server?.voice[this.channelId]?.find((p) => p.token === this.server?.you.token)
  }

  engineOptions(): EngineOptions {
    const s = this.settings
    const ch = this.server?.channels.find((c) => c.id === this.channelId)
    const max = ch?.bitrate_kbps || this.server?.voiceDefaultKbps || 0
    return { inputDevice: s.inputDevice, outputDevice: s.outputDevice, echoCancellation: s.echoCancellation, noiseSuppression: s.noiseSuppression,
      autoGain: s.autoGain, musicMode: s.musicMode, testTone: s.testTone, bitrateKbps: effectiveBitrate(s, max), inputGain: clampInputGain(s.inputGain) }
  }

  private makeEngine(): VoiceEngine {
    const o = this.engineOptions()
    const e: VoiceEngine = nativeFactory ? nativeFactory(o) : new BrowserEngine(o)
    e.onLevel((db) => { this.level = db; this.applyTransmit() })
    e.onGate((open) => { if (this.wantGate() === 'vad') this.transmitting = open })
    this.lastGate = ''
    e.onFailed((why) => { this.note('engine failed: ' + why); this.fail(why) })
    e.onNotice?.((text) => { this.note('engine: ' + text); this.showNotice(text) })
    for (const [t, g] of Object.entries(this.settings.volumes)) e.setVolume(t, g)
    e.setDeafened(this.deafened)
    return e
  }

  async join(server: ServerState, channelId: number) {
    if (this.server === server && this.channelId === channelId && this.status !== 'failed') return
    if (this.status !== 'idle') await this.leave(true)
    this.server = server
    this.channelId = channelId
    this.status = 'connecting'
    this.error = ''
    this.bind(server)
    try {
      await this.connect()
      if (this.settings.sounds) softCue('join')
    } catch (e: any) {
      this.note('join failed: ' + (e?.msg ?? e?.message ?? e?.code ?? e))
      this.fail(e?.msg ?? e?.message ?? 'Could not join voice.')
    }
    this.syncGlobalPtt()
  }

  private async connect() {
    const server = this.server!
    this.engine?.close()
    this.engine = this.makeEngine()
    const r = await server.conn.request<{ sdp: string; channel_id: number }>('voice.join', { channel_id: this.channelId, muted: this.muted, deafened: this.deafened })
    this.note('offer (join)')
    const ans = await this.engine.answer(r.sdp)
    await server.conn.request('voice.answer', { sdp: ans })
    this.status = 'connected'
    this.applyTransmit()
    this.startStats()
    if (this.settings.allowVoiceClips) server.conn.request('voice.clips', { allow: true }).catch(() => {})
  }

  // --- Voice clips (desktop app): the last 30 s of the people who allow it, kept only on this computer
  // and only after "Keep voice clips". Everyone in the channel sees a note when someone saves one.
  keepingVoice = $state(false)
  clipMsg = $state('')
  get canVoiceClip() { return usesNativeEngine() && this.status === 'connected' }
  /** Turn "Allow voice clips" on or off (also tells the server right away when in voice). */
  setAllowVoiceClips(on: boolean) {
    this.settings.allowVoiceClips = on
    this.save()
    if (this.status === 'connected') this.server?.conn.request('voice.clips', { allow: on }).catch(() => {})
    this.syncClipAllow()
  }
  /** Who may be in my clip now: people here who allow voice clips, and me if I do. */
  clipAllowed(): string[] {
    const s = this.server
    if (!s) return []
    const ps = s.voice[this.channelId] ?? []
    const t = ps.filter((p) => p.voice_clips && p.token !== s.token).map((p) => p.token)
    if (this.settings.allowVoiceClips) t.push('@self')
    return t
  }
  syncClipAllow() { if (this.keepingVoice) this.engine?.clipAllow?.(this.clipAllowed()) }
  async keepVoiceClips(on: boolean) {
    if (!this.engine?.clipKeep) return
    await this.engine.clipKeep(on ? 30 : null)
    this.keepingVoice = on
    this.syncClipAllow()
    this.note(on ? 'keeping voice clips' : 'stopped keeping voice clips')
  }
  async saveVoiceClip() {
    if (!this.engine?.clipSave || !this.server) return
    const d = new Date(), pad = (n: number) => String(n).padStart(2, '0')
    const name = `Decibel voice clip ${this.server.server.name} ${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}.${pad(d.getMinutes())}.${pad(d.getSeconds())}.wav`
    try {
      const path = await this.engine.clipSave(name)
      this.server.conn.request('clip.saved', { kind: 'voice' }).catch(() => {})
      this.clipMsg = 'Saved to Downloads'
      this.note('voice clip saved: ' + path)
    } catch (e: any) { this.clipMsg = String(e?.message ?? e) }
    setTimeout(() => (this.clipMsg = ''), 4000)
  }

  /** The last soundboard sound in my voice channel (for a short note in the voice room). */
  lastSound = $state<{ by: string; name: string; at: number } | null>(null)

  private bind(server: ServerState) {
    this.off.forEach((f) => f())
    this.off = [
      server.conn.on('sound.played', ({ channel_id, hash, name, by }) => {
        if (channel_id !== this.channelId || this.deafened) return
        this.lastSound = { by, name, at: Date.now() }
        soundPlayer.play(server.fileUrl(hash), hash, this.settings.soundboardVolume ?? 0.5, this.settings.outputDevice).catch((e) => this.note('sound: ' + e))
      }),
      server.conn.on('voice.offer', ({ sdp, channel_id }) => {
        if (channel_id !== this.channelId || !this.engine) return
        this.note('offer (renegotiate)')
        const eng = this.engine
        this.offers = this.offers.then(async () => {
          try {
            const ans = await eng.answer(sdp)
            if (eng === this.engine) await server.conn.request('voice.answer', { sdp: ans })
          } catch (e: any) { this.note('answer failed: ' + (e?.msg ?? e?.message ?? e)) }
        })
      }),
      server.conn.on('voice.ended', ({ reason, channel_id }) => {
        if (channel_id !== this.channelId) return
        this.note('ended: ' + reason)
        const why: Record<string, string> = {
          replaced: 'You joined voice from another device.', disconnected: 'A moderator disconnected you from voice.',
          forbidden: 'You no longer have permission to be in this voice channel.', timeout: 'You were timed out.',
          grace: 'Lost connection to the server.', failed: 'The voice connection failed.', kicked: 'You were removed from the server.', banned: 'You were removed from the server.',
        }
        if (reason === 'grace' || reason === 'failed') { this.retry(); return }
        this.stopLocal()
        this.error = why[reason] ?? ''
      }),
      server.conn.on('voice.move', ({ channel_id }) => {
        this.note('moved to ' + channel_id)
        this.join(server, channel_id)
      }),
      server.conn.on('welcome', () => this.resume()),
    ]
  }

  /** After the chat connection came back: keep the voice connection if the server still has it. */
  private async resume() {
    if (!this.server || this.status === 'idle') return
    try {
      const r = await this.server.conn.request<{ resumed: boolean; channel_id: number }>('voice.resume', {})
      this.note('resume: ' + (r.resumed ? 'kept' : 'rejoin'))
      if (!r.resumed || r.channel_id !== this.channelId) await this.retry()
    } catch { await this.retry() }
  }

  private retrying = false
  private async retry() {
    if (this.retrying || !this.server) return
    this.retrying = true
    this.status = 'reconnecting'
    try {
      for (let i = 0; i < 5 && this.server; i++) {
        try { await this.connect(); return } catch (e: any) {
          this.note('reconnect failed: ' + (e?.msg ?? e?.message ?? e))
          if (e?.code === 'forbidden' || e?.code === 'full' || e?.code === 'not_found' || e?.code === 'voice_off') { this.fail(e.msg); return }
          await new Promise((r) => setTimeout(r, 1000 * (i + 1)))
        }
      }
      this.fail('Could not reconnect to voice.')
    } finally { this.retrying = false }
  }

  /** A short message under the voice bar (device switched etc.); fades after 10 s. */
  notice = $state('')
  private noticeTimer: ReturnType<typeof setTimeout> | null = null
  private showNotice(text: string) {
    this.notice = text
    if (this.noticeTimer) clearTimeout(this.noticeTimer)
    this.noticeTimer = setTimeout(() => (this.notice = ''), 10_000)
  }

  private fail(why: string) {
    // Tell the server too: otherwise we stay listed in the channel (a ghost) until we reconnect.
    this.server?.conn.request('voice.leave', {}).catch(() => {})
    this.stopLocal()
    this.error = why
    this.status = 'idle'
  }

  private startStats() {
    if (this.statsTimer) clearInterval(this.statsTimer)
    this.net.reset()
    this.statsTimer = setInterval(async () => {
      if (!this.engine) return
      this.stats = await this.engine.stats()
      // Tell the room only the rough bucket of my own connection, when it changes (older servers ignore it).
      const q = this.net.feed(netQuality(this.stats.rttMs, this.stats.lossPct))
      if (q) this.server?.conn.request('voice.net', { net: q }).catch(() => {})
    }, 2000)
  }

  /** Called when the call ends (screen share cleans up). */
  private stopHooks: (() => void)[] = []
  onStop(fn: () => void) { this.stopHooks.push(fn) }

  private stopLocal() {
    this.keepingVoice = false
    this.stopHooks.forEach((f) => f())
    this.engine?.close()
    this.engine = null
    this.off.forEach((f) => f())
    this.off = []
    if (this.statsTimer) clearInterval(this.statsTimer)
    this.statsTimer = null
    this.status = 'idle'
    this.transmitting = false
    this.level = -100
    this.stats = {}
    this.server = null
    this.channelId = 0
    this.syncGlobalPtt()
  }

  async leave(quiet = false) {
    const s = this.server
    this.stopLocal()
    if (s) await s.conn.request('voice.leave', {}).catch(() => {})
    if (!quiet && this.settings.sounds) softCue('leave')
  }

  toggleMute() {
    this.muted = !this.muted
    if (!this.muted && this.deafened) this.deafened = false
    this.pushSelf()
  }

  toggleDeafen() {
    this.deafened = !this.deafened
    this.engine?.setDeafened(this.deafened)
    this.pushSelf()
  }

  private pushSelf() {
    this.applyTransmit()
    if (this.settings.sounds) softCue(this.muted || this.deafened ? 'off' : 'on')
    this.server?.conn.request('voice.self', { muted: this.muted || this.deafened, deafened: this.deafened }).catch(() => {})
  }

  volume(token: string) { return this.settings.volumes[token] ?? 1 }

  setVolume(token: string, gain: number) {
    const g = Math.max(0, Math.min(2, gain))
    if (g === 1) delete this.settings.volumes[token]
    else this.settings.volumes[token] = g
    this.engine?.setVolume(token, g)
    this.save()
  }

  /** Persist settings and push changed options into a running engine. */
  save() {
    this.saveFn($state.snapshot(this.settings) as VoiceSettings)
    this.engine?.update(this.engineOptions()).catch((e) => this.note('update failed: ' + e))
    this.applyTransmit()
    this.syncGlobalPtt()
  }

  /** Debug info for the debug panel. */
  debug() {
    return { status: this.status, channel: this.channelId, server: this.server?.hostPort, engine: this.engine?.kind ?? 'none',
      transmitting: this.transmitting, level: Math.round(this.level), stats: this.stats, globalPtt: this.globalPttActive }
  }
}

export const voice = new VoiceState()
if (typeof window !== "undefined") (window as any).decibelVoice = voice
