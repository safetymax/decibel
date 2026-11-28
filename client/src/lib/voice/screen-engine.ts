// Screen share engines: how this device captures and shows streams. The browser engine uses the
// browser's WebRTC; the desktop app registers a native one (libwebrtc capture + Rust decoding).
import { gathered } from './browser'

export type Quality = '720p30' | '1080p30' | '1080p60'
export const QUALITIES: { id: Quality; label: string; hint: string; w: number; h: number; fps: number; kbps: number }[] = [
  { id: '720p30', label: '720p, 30 fps', hint: 'Light on your connection. Good for slides and code.', w: 1280, h: 720, fps: 30, kbps: 2500 },
  { id: '1080p30', label: '1080p, 30 fps', hint: 'Sharp text, most games.', w: 1920, h: 1080, fps: 30, kbps: 4500 },
  { id: '1080p60', label: '1080p, 60 fps', hint: 'Smooth for fast games. Needs a good upload.', w: 1920, h: 1080, fps: 60, kbps: 8000 },
]
export const quality = (q: Quality) => QUALITIES.find((x) => x.id === q) ?? QUALITIES[1]

/** What a viewer shows: a MediaStream (browser) or a canvas fed by the desktop app. */
export type StreamView = { kind: 'media'; stream: MediaStream } | { kind: 'canvas'; attach(c: HTMLCanvasElement): () => void }

export interface ShareStats { fps?: number; width?: number; height?: number; kbps?: number
  /** Sender only: why the encoder lowers quality right now ('bandwidth' = upload, 'cpu' = computer). */
  limit?: 'bandwidth' | 'cpu' | 'other' }

export interface ScreenEngine {
  readonly kind: 'browser' | 'native'
  /** Can send and play the sound of a share (the server relays it only to apps that say so). */
  readonly canSound: boolean
  /** Desktop app (Linux): volume of a share's sound, which plays in the native voice mixer (0-1). */
  setStreamVolume?(token: string, gain: number): void
  /** Capture (asks the user what to share) and answer the server's upload offer. sound = also capture the shared app's/system sound. */
  share(offer: string, q: Quality, maxKbps: number, sound?: boolean): Promise<string>
  stopShare(): void
  /** What I share, shown to me (local, no network); null when this engine has none. */
  localView(): StreamView | null
  /** Called when the shared source ends by itself (window closed, "Stop sharing" in the browser bar). */
  onShareEnded(fn: () => void): void
  /** Answer an offer for the watch connection. */
  answerWatch(offer: string): Promise<string>
  /** A stream appeared or went away on the watch connection. */
  onStream(fn: (token: string, view: StreamView | null) => void): void
  closeWatch(): void
  shareStats(): Promise<ShareStats>
  watchStats(token: string): Promise<ShareStats>
  close(): void
}

export class BrowserScreenEngine implements ScreenEngine {
  readonly kind = 'browser' as const
  readonly canSound = true
  /** One MediaStream per sharer: their video plus, when sent, their sound. */
  private streams = new Map<string, MediaStream>()
  private pub: RTCPeerConnection | null = null
  private sub: RTCPeerConnection | null = null
  private capture: MediaStream | null = null
  private endedFns: (() => void)[] = []
  private streamFns: ((t: string, v: StreamView | null) => void)[] = []
  private byMid = new Map<string, string>()
  private last = new Map<string, { at: number; bytes: number; frames: number }>()

  onShareEnded(fn: () => void) { this.endedFns.push(fn) }
  onStream(fn: (t: string, v: StreamView | null) => void) { this.streamFns.push(fn) }

  async share(offer: string, q: Quality, maxKbps: number, sound = false) {
    this.stopShare()
    const Q = quality(q)
    // sound: Chromium/WebView2 offer 'Share system audio' (screens) or 'Share tab audio'; raw, no voice processing
    this.capture = await navigator.mediaDevices.getDisplayMedia({ video: { width: { ideal: Q.w }, height: { ideal: Q.h }, frameRate: { ideal: Q.fps, max: Q.fps } },
      audio: sound ? { echoCancellation: false, noiseSuppression: false, autoGainControl: false } : false, ...(sound ? { systemAudio: 'include' } : {}) } as DisplayMediaStreamOptions)
    const track = this.capture.getVideoTracks()[0]
    track.contentHint = Q.fps >= 60 ? 'motion' : 'detail'
    track.addEventListener('ended', () => this.endedFns.forEach((f) => f()))
    const pc = new RTCPeerConnection({ bundlePolicy: 'max-bundle' })
    this.pub = pc
    await pc.setRemoteDescription({ type: 'offer', sdp: offer })
    const tr = pc.getTransceivers().find((t) => t.receiver.track.kind === 'video')
    if (!tr) throw new Error('The server offered no video slot.')
    tr.direction = 'sendonly'
    await tr.sender.replaceTrack(track)
    tr.sender.setStreams?.(this.capture)
    // the sound slot (only offered when asked): send the captured sound, or nothing if the picker gave none
    const atr = pc.getTransceivers().find((t) => t !== tr && t.receiver.track.kind === 'audio')
    if (atr) {
      const a = this.capture.getAudioTracks()[0]
      if (a) { atr.direction = 'sendonly'; await atr.sender.replaceTrack(a); atr.sender.setStreams?.(this.capture) } else atr.direction = 'inactive'
    }
    const ans = await pc.createAnswer()
    await pc.setLocalDescription(ans)
    const p = tr.sender.getParameters()
    p.encodings = [{ ...(p.encodings?.[0] ?? {}), maxBitrate: Math.min(Q.kbps, maxKbps) * 1000, maxFramerate: Q.fps }]
    // 60 fps: balance frame rate and sharpness ('maintain-framerate' dropped the resolution hard and
    // looked very compressed); 30 fps: keep text sharp.
    ;(p as any).degradationPreference = Q.fps >= 60 ? 'balanced' : 'maintain-resolution'
    await tr.sender.setParameters(p).catch(() => {})
    await gathered(pc)
    return pc.localDescription!.sdp
  }

  localView(): StreamView | null { return this.capture ? { kind: 'media', stream: this.capture } : null }

  stopShare() {
    this.capture?.getTracks().forEach((t) => t.stop())
    this.capture = null
    this.pub?.close()
    this.pub = null
  }

  async answerWatch(offer: string) {
    if (!this.sub) {
      const pc = new RTCPeerConnection({ bundlePolicy: 'max-bundle' })
      this.sub = pc
      pc.ontrack = (e) => {
        const token = e.streams[0]?.id
        const mid = e.transceiver?.mid ?? e.track.id
        if (!token) return
        const before = this.byMid.get(mid)
        if (before && before !== token) { this.streams.delete(before); this.streamFns.forEach((f) => f(before, null)) }
        this.byMid.set(mid, token)
        // video and sound of one sharer arrive as two tracks with the same stream id: keep them together
        const old = this.streams.get(token)
        const keep = (old?.getTracks() ?? []).filter((t) => t.kind !== e.track.kind && t.readyState !== 'ended')
        const ms = new MediaStream([...keep, e.track])
        this.streams.set(token, ms)
        this.streamFns.forEach((f) => f(token, { kind: 'media', stream: ms }))
      }
    }
    await this.sub.setRemoteDescription({ type: 'offer', sdp: offer })
    const ans = await this.sub.createAnswer()
    await this.sub.setLocalDescription(ans)
    // Transceivers the server stopped using: their stream is gone.
    for (const t of this.sub.getTransceivers()) {
      if (t.mid && (t.currentDirection === 'inactive' || t.currentDirection === 'sendonly' || t.receiver.track.readyState === 'ended')) {
        const tok = this.byMid.get(t.mid)
        if (tok) {
          this.byMid.delete(t.mid)
          // only the sound went away: keep showing the video
          const rest = [...this.byMid.values()].includes(tok)
          if (rest && t.receiver.track.kind === 'audio') {
            const ms = new MediaStream((this.streams.get(tok)?.getTracks() ?? []).filter((x) => x.kind !== 'audio'))
            this.streams.set(tok, ms); this.streamFns.forEach((f) => f(tok, { kind: 'media', stream: ms }))
          } else { this.streams.delete(tok); this.streamFns.forEach((f) => f(tok, null)) }
        }
      }
    }
    await gathered(this.sub)
    return this.sub.localDescription!.sdp
  }

  closeWatch() {
    this.sub?.close()
    this.sub = null
    for (const tok of new Set(this.byMid.values())) this.streamFns.forEach((f) => f(tok, null))
    this.byMid.clear()
    this.streams.clear()
  }

  private async rtpStats(pc: RTCPeerConnection | null, type: 'outbound-rtp' | 'inbound-rtp', key: string, match?: (r: any) => boolean): Promise<ShareStats> {
    if (!pc) return {}
    const rep = await pc.getStats()
    let out: ShareStats = {}
    rep.forEach((r: any) => {
      if (r.type !== type || r.kind !== 'video' || (match && !match(r))) return
      const now = performance.now(), bytes = type === 'outbound-rtp' ? r.bytesSent : r.bytesReceived
      const frames = type === 'outbound-rtp' ? r.framesEncoded : r.framesDecoded
      const prev = this.last.get(key)
      this.last.set(key, { at: now, bytes, frames })
      const lim = r.qualityLimitationReason
      out = { limit: lim === 'bandwidth' || lim === 'cpu' ? lim : lim && lim !== 'none' ? 'other' : undefined, width: r.frameWidth, height: r.frameHeight, fps: r.framesPerSecond ?? (prev ? Math.round(((frames - prev.frames) * 1000) / (now - prev.at)) : undefined),
        kbps: prev ? Math.round(((bytes - prev.bytes) * 8) / (now - prev.at)) : undefined }
    })
    return out
  }

  shareStats() { return this.rtpStats(this.pub, 'outbound-rtp', 'pub') }
  watchStats(token: string) {
    const mids = new Set([...this.byMid].filter(([, t]) => t === token).map(([m]) => m))
    return this.rtpStats(this.sub, 'inbound-rtp', 'sub:' + token, (r) => !r.mid || mids.has(r.mid))
  }

  close() { this.stopShare(); this.closeWatch() }
}
