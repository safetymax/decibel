// Desktop app: voice runs in Rust (Google's libwebrtc), because the Linux webview has no usable WebRTC.
// Signaling still goes through the chat connection; Rust only answers offers and handles audio.
import { setNativeScreenEngine } from './screen.svelte'
import { NativeScreenEngine, HybridScreenEngine } from './screen-native'
import { listAudioApps } from './share-native'
import type { Device, EngineOptions, EngineStats, GateMode, VoiceEngine } from './engine'
import { setNativeEngine, voice } from './voice.svelte'
import { browserDevices } from './browser'
import { rid } from './rid'

const T = () => (globalThis as any).__TAURI__
const isDesktop = () => typeof window !== 'undefined' && !!T()?.core

export class NativeEngine implements VoiceEngine {
  /** Names this engine in Rust (desktop/src-tauri/src/slot.rs): close only ever ends this one. */
  private id = rid()
  readonly kind = 'native' as const
  private opened: Promise<void> | null = null
  private un: (() => void)[] = []
  private levelFns: ((db: number) => void)[] = []
  private failFns: ((why: string) => void)[] = []
  private gateFns: ((open: boolean) => void)[] = []
  private noticeFns: ((text: string) => void)[] = []
  private closed = false

  constructor(private o: EngineOptions) {}

  onLevel(fn: (db: number) => void) { this.levelFns.push(fn) }
  onFailed(fn: (why: string) => void) { this.failFns.push(fn) }
  onGate(fn: (open: boolean) => void) { this.gateFns.push(fn) }
  onNotice(fn: (text: string) => void) { this.noticeFns.push(fn) }

  private open() {
    this.opened ??= (async () => {
      const ev = T().event
      this.un.push(await ev.listen('voice-level', (e: { payload: { db: number } }) => this.levelFns.forEach((f) => f(e.payload.db))))
      this.un.push(await ev.listen('voice-gate', (e: { payload: { open: boolean } }) => this.gateFns.forEach((f) => f(e.payload.open))))
      this.un.push(await ev.listen('voice-notice', (e: { payload: { text: string } }) => this.noticeFns.forEach((f) => f(e.payload.text))))
      this.un.push(await ev.listen('voice-failed', (e: { payload: { why: string } }) => this.failFns.forEach((f) => f(e.payload.why))))
      await T().core.invoke('voice_open', { opts: this.o, id: this.id })
    })()
    return this.opened
  }

  async answer(offerSdp: string) {
    await this.open()
    return (await T().core.invoke('voice_answer', { sdp: offerSdp })) as string
  }

  private fire(cmd: string, args: Record<string, unknown>) {
    if (this.closed) return
    T().core.invoke(cmd, args).catch(() => {})
  }

  setGate(mode: GateMode, thresholdDb: number) { this.fire('voice_set_gate', { mode, thresholdDb }) }
  setDeafened(on: boolean) { this.fire('voice_set_deafened', { on }) }
  setVolume(token: string, gain: number) { this.fire('voice_set_volume', { token, gain }) }
  async clipKeep(secs: number | null) { await T().core.invoke('voice_clip_keep', { secs }) }
  clipAllow(tokens: string[]) { this.fire('voice_clip_allow', { tokens }) }
  async clipSave(name: string): Promise<string> { return T().core.invoke('voice_clip_save', { name }) }
  async update(o: EngineOptions) { this.o = o; if (this.opened) await T().core.invoke('voice_update', { opts: o }) }
  async stats(): Promise<EngineStats> { return this.opened ? ((await T().core.invoke('voice_stats')) as EngineStats) : {} }

  close() {
    if (this.closed) return
    this.closed = true
    this.un.forEach((f) => f())
    // With this engine's id: a close that arrives after the next engine opened leaves that one alone.
    T().core.invoke('voice_close', { id: this.id }).catch(() => {})
  }
}

/** Input and output devices (native list in the desktop app, browser list otherwise). */
export async function listDevices(): Promise<{ inputs: Device[]; outputs: Device[]; native: boolean }> {
  if (isDesktop()) {
    try { return { ...((await T().core.invoke('voice_devices')) as { inputs: Device[]; outputs: Device[] }), native: true } } catch { /* old build */ }
  }
  return { ...(await browserDevices()), native: false }
}

/** Mic test outside a call: level events only (desktop), or null to let the browser path handle it. */
export async function nativeMicTest(o: EngineOptions, on: (db: number) => void): Promise<(() => void) | null> {
  if (!isDesktop()) return null
  const un = await T().event.listen('voice-level', (e: { payload: { db: number } }) => on(e.payload.db))
  try { await T().core.invoke('voice_mic_test', { opts: o, on: true }) } catch { un(); return null }
  return () => { un(); T().core.invoke('voice_mic_test', { opts: o, on: false }).catch(() => {}) }
}

export function initDesktopVoice() {
  if (!isDesktop()) return
  setNativeEngine((o) => new NativeEngine(o))
  // Screen share: capture is native everywhere (our own picker; Wayland: the system's portal).
  // Watching: the Linux webview has no WebRTC, so the Rust side decodes; Windows (WebView2) watches
  // with the browser engine.
  if (typeof RTCPeerConnection === 'undefined') {
    setNativeScreenEngine(() => new NativeScreenEngine(), { canShare: true, picker: true })
    // Linux: share one app's sound when PipeWire's pw-record is there (and hear shares' sound in the voice mixer)
    listAudioApps().then((r) => {
      if (!r.available) return
      NativeScreenEngine.soundOk = true
      setNativeScreenEngine(() => new NativeScreenEngine(), { canShare: true, picker: true, sound: true, soundApps: true })
    })
  }
  // Windows: sharing WITH sound uses the system's share dialog (it has 'Share system audio'); without sound our own picker
  else setNativeScreenEngine(() => new HybridScreenEngine(), { canShare: true, picker: true, sound: true })
  let handler: ((down: boolean) => void) | null = null
  T().event.listen('voice-ptt', (e: { payload: { down: boolean } }) => handler?.(e.payload.down))
  voice.setGlobalPtt({
    async register(key, fn) {
      // Wayland has no global key grabs for apps (without the portal); say so instead of pretending.
      const session = (await T().core.invoke('voice_session_type').catch(() => '')) as string
      if (session === 'wayland') return false
      handler = fn
      return (await T().core.invoke('voice_ptt_set', { key })) as boolean
    },
    async unregister() { handler = null; await T().core.invoke('voice_ptt_set', { key: '' }) },
  })
}
