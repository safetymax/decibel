// Desktop app: sharing a screen or window through the Rust side (desktop/voice-core/src/share.rs).
// Our own picker lists screens + windows with thumbnails (Windows, X11); under Wayland the system's
// portal picker asks instead. My own preview arrives as JPEG frames like screen viewing.
import { quality, type Quality, type ShareStats, type StreamView } from './screen-engine'
import { rid } from './rid'

const T = () => (globalThis as any).__TAURI__

export type ShareSource = { kind: 'screen'; id: number } | { kind: 'window'; id: number } | { kind: 'portal' } | { kind: 'test_pattern' }
export interface SourceInfo { source: ShareSource; title: string; thumb: number[] | Uint8Array }
export interface AudioApp { key: string; name: string }

/** Linux app: apps playing sound right now (PipeWire); available = this computer can share app sound at all. */
export async function listAudioApps(): Promise<{ available: boolean; apps: AudioApp[] }> {
  try { return await T().core.invoke('share_audio_apps') } catch { return { available: false, apps: [] } }
}

/** Screens and windows to pick from (portal = the system picker asks, the list is empty). */
export async function listSources(thumbs = true): Promise<{ portal: boolean; sources: SourceInfo[] }> {
  return T().core.invoke('share_sources', { thumbs })
}

/** A thumbnail (JPEG with the 4-byte size header) as an object URL; '' when there is none. */
export function thumbUrl(t: number[] | Uint8Array): string {
  const b = t instanceof Uint8Array ? t : new Uint8Array(t)
  return b.length > 8 ? URL.createObjectURL(new Blob([b.subarray(4)], { type: 'image/jpeg' })) : ''
}

/** Draws JPEG frames (4-byte size header) from a Tauri channel onto a canvas, acking each one. */
export function drawFrames(canvas: HTMLCanvasElement, start: (ch: any, w: number, h: number) => void, resize: (w: number, h: number) => void, ack: () => void, stop: () => void) {
  const ctx = canvas.getContext('2d')!
  const ch = new (T().core.Channel)()
  let alive = true
  ch.onmessage = async (buf: ArrayBuffer | number[]) => {
    const b = buf instanceof ArrayBuffer ? new Uint8Array(buf) : new Uint8Array(buf)
    try {
      const w = b[0] | (b[1] << 8), h = b[2] | (b[3] << 8)
      const bmp = await createImageBitmap(new Blob([b.subarray(4)], { type: 'image/jpeg' }))
      if (alive) {
        if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h }
        ctx.drawImage(bmp, 0, 0)
      }
      bmp.close()
    } finally { if (alive) ack() }
  }
  const size = () => { const r = canvas.getBoundingClientRect(), d = globalThis.devicePixelRatio || 1; return { w: Math.round(r.width * d), h: Math.round(r.height * d) } }
  const s = size()
  start(ch, s.w, s.h)
  const ro = new ResizeObserver(() => { const n = size(); resize(n.w, n.h) })
  ro.observe(canvas)
  return () => { alive = false; ro.disconnect(); stop() }
}

/** The sending half of a desktop screen engine. Pick a source first (`source`), then share. */
export class NativeShare {
  /** What the next share() captures; null = no native source chosen. */
  source: ShareSource | null = null
  /** Linux: the app whose sound goes with the share (null = no sound). */
  soundApp: string | null = null
  private active = false
  private endedFns: (() => void)[] = []
  /** Why the last share ended by itself (shown by the screen state). */
  endedWhy = ''
  /** The current share's id (slot.rs): a late stop can't end a newer share. */
  private shareId = ''

  constructor() {
    T().event.listen('screen-share-ended', (e: { payload: string }) => {
      this.endedWhy = e.payload
      this.active = false
      this.endedFns.forEach((f) => f())
    })
  }

  onEnded(fn: () => void) { this.endedFns.push(fn) }

  async share(offer: string, q: Quality, maxKbps: number, sound = false): Promise<string> {
    const Q = quality(q)
    const source = this.source ?? { kind: 'portal' }
    const ans: string = await T().core.invoke('share_start', { source, quality: { width: Q.w, height: Q.h, fps: Q.fps, kbps: Math.min(Q.kbps, maxKbps || Q.kbps) }, offer, soundApp: sound ? this.soundApp : null, id: (this.shareId = rid()) })
    this.active = true
    return ans
  }

  stop() {
    if (this.active) T().core.invoke('share_stop', { id: this.shareId }).catch(() => {})
    this.active = false
  }

  localView(): StreamView | null {
    if (!this.active) return null
    return {
      kind: 'canvas',
      attach: (canvas) => drawFrames(canvas,
        (channel, maxW, maxH) => T().core.invoke('share_preview', { maxW, maxH, channel }).catch(() => {}),
        () => {},
        () => T().core.invoke('share_preview_ack').catch(() => {}),
        () => T().core.invoke('share_unpreview').catch(() => {})),
    }
  }

  async stats(): Promise<ShareStats> {
    const s = await T().core.invoke('share_stats').catch(() => null)
    return s && s.frames ? { width: s.width, height: s.height, fps: s.fps } : {}
  }
}
