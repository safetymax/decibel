// Desktop app (Linux): screen share viewing through the Rust side (desktop/voice-core/src/screen.rs),
// because the Linux webview has no WebRTC. Frames arrive as JPEG over a Tauri channel and are drawn
// on the tile's canvas; the Rust side sends the next frame only after we drew this one.
import { BrowserScreenEngine, type Quality, type ScreenEngine, type ShareStats, type StreamView } from './screen-engine'
import { NativeShare, drawFrames } from './share-native'
import { rid } from './rid'

const T = () => (globalThis as any).__TAURI__

export class NativeScreenEngine implements ScreenEngine {
  readonly kind = 'native' as const
  /** Sound in shares: one app's sound via PipeWire (Linux), when pw-record is there (set by native.ts). */
  static soundOk = false
  get canSound() { return NativeScreenEngine.soundOk }
  readonly canShare = true
  /** Sending (capture in Rust); pick `share.source` before share(). */
  readonly native = new NativeShare()
  private streamFns: ((t: string, v: StreamView | null) => void)[] = []
  private unlisten: (() => void) | null = null

  constructor() {
    T().event.listen('screen-stream', (e: { payload: { token: string; on: boolean } }) => {
      const { token, on } = e.payload
      this.streamFns.forEach((f) => f(token, on ? this.canvasView(token) : null))
    }).then((u: () => void) => (this.unlisten = u))
  }

  onShareEnded(fn: () => void) { this.native.onEnded(fn) }
  onStream(fn: (t: string, v: StreamView | null) => void) { this.streamFns.push(fn) }
  share(offer: string, q: Quality, max: number, sound = false): Promise<string> { return this.native.share(offer, q, max, sound) }
  setStreamVolume(token: string, gain: number) { T().core.invoke('voice_set_volume', { token: 'share:' + token, gain }).catch(() => {}) }
  stopShare() { this.native.stop() }
  localView(): StreamView | null { return this.native.localView() }

  /** The current watch session (slot.rs): a late close for an old one leaves the new one alone. */
  private watchId = rid()
  answerWatch(offer: string): Promise<string> { return T().core.invoke('screen_watch_answer', { sdp: offer, id: this.watchId }) }
  closeWatch() { T().core.invoke('screen_watch_close', { id: this.watchId }).catch(() => {}); this.watchId = rid() }

  /** A view that draws `token`'s frames on whatever canvas the tile gives it. */
  private canvasView(token: string): StreamView {
    return {
      kind: 'canvas',
      attach: (canvas: HTMLCanvasElement) => drawFrames(canvas,
        (channel, maxW, maxH) => T().core.invoke('screen_view', { token, maxW, maxH, channel }).catch(() => {}),
        (maxW, maxH) => T().core.invoke('screen_resize', { token, maxW, maxH }).catch(() => {}),
        () => T().core.invoke('screen_ack', { token }).catch(() => {}),
        () => T().core.invoke('screen_unview', { token }).catch(() => {})),
    }
  }

  shareStats(): Promise<ShareStats> { return this.native.stats() }
  async watchStats(token: string): Promise<ShareStats> {
    const s = await T().core.invoke('screen_watch_stats', { token }).catch(() => null)
    return s ? { width: s.width, height: s.height, fps: s.shown_fps } : {}
  }
  close() { this.stopShare(); this.closeWatch(); this.unlisten?.() }
}

/** Windows app: WebView2 has WebRTC, so watching stays in the browser engine; sharing captures
 *  natively with our own picker (Chromium's picker only as a fallback when native capture fails). */
export class HybridScreenEngine extends BrowserScreenEngine {
  readonly native = new NativeShare()
  private nativeOn = false
  private ended: (() => void)[] = []
  constructor() {
    super()
    this.native.onEnded(() => this.ended.forEach((f) => f()))
    super.onShareEnded(() => this.ended.forEach((f) => f()))
  }
  onShareEnded(fn: () => void) { this.ended.push(fn) }
  async share(offer: string, q: Quality, max: number, sound = false): Promise<string> {
    if (sound) { this.nativeOn = false; return super.share(offer, q, max, true) } // the system dialog can capture sound
    if (this.native.source) {
      try { const a = await this.native.share(offer, q, max); this.nativeOn = true; return a } catch (e) {
        console.warn('[screen] native capture failed, using the browser picker', e)
      }
    }
    this.nativeOn = false
    return super.share(offer, q, max, false)
  }
  stopShare() { this.native.stop(); this.nativeOn = false; super.stopShare() }
  localView(): StreamView | null { return this.nativeOn ? this.native.localView() : super.localView() }
  shareStats(): Promise<ShareStats> { return this.nativeOn ? this.native.stats() : super.shareStats() }
}
