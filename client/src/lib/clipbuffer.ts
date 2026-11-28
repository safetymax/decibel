/** Clips (docs/research/2026-11-26-clips-design.md): a rolling recording of a stream you watch, kept
 *  only on this device. ClipBuffer is pure (vitest clipbuffer.test.ts): it keeps the recorder's first
 *  chunk (the WebM header) plus the chunks of the last `seconds`. ClipRecorder wraps MediaRecorder. */

export const CLIP_SECONDS = 30

export class ClipBuffer<T = Blob> {
  private head: T | null = null
  private chunks: { at: number; data: T }[] = []
  constructor(private seconds = CLIP_SECONDS) {}
  push(data: T, at: number) {
    if (this.head === null) { this.head = data; return }
    this.chunks.push({ at, data })
    const from = at - this.seconds * 1000
    while (this.chunks.length && this.chunks[0].at < from) this.chunks.shift()
  }
  /** Header + the kept chunks, or null before anything was recorded. */
  parts(): T[] | null { return this.head === null ? null : [this.head, ...this.chunks.map((c) => c.data)] }
  /** Seconds covered right now (for the button label). */
  covered(now: number): number { return this.chunks.length ? Math.min(this.seconds, Math.round((now - this.chunks[0].at) / 1000) + 1) : 0 }
  clear() { this.head = null; this.chunks = [] }
}

/** Records a stream into a ClipBuffer while on. */
export class ClipRecorder {
  private rec: MediaRecorder | null = null
  readonly buf = new ClipBuffer<Blob>()
  mime = ''
  start(stream: MediaStream) {
    this.stop()
    const types = ['video/webm;codecs=vp8,opus', 'video/webm;codecs=vp8', 'video/webm']
    this.mime = types.find((t) => typeof MediaRecorder !== 'undefined' && MediaRecorder.isTypeSupported(t)) ?? 'video/webm'
    this.rec = new MediaRecorder(stream, { mimeType: this.mime, videoBitsPerSecond: 4_000_000 })
    this.rec.ondataavailable = (e) => { if (e.data.size) this.buf.push(e.data, performance.now()) }
    this.rec.start(1000)
  }
  get on() { return !!this.rec && this.rec.state === 'recording' }
  /** The last 30 s as one file (asks the recorder for what it has right now first). */
  async clip(): Promise<Blob | null> {
    if (this.rec?.state === 'recording') {
      await new Promise<void>((r) => { const h = () => { this.rec?.removeEventListener('dataavailable', h); r() }; this.rec!.addEventListener('dataavailable', h); this.rec!.requestData() })
    }
    const p = this.buf.parts()
    return p ? new Blob(p, { type: this.mime.split(';')[0] }) : null
  }
  stop() { try { this.rec?.stop() } catch { /* already stopped */ } this.rec = null; this.buf.clear() }
}
