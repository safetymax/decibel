/** Soundboard: preparing clips before upload and playing them when someone in your voice room
 *  triggers one. Sounds are never mixed into anyone's voice: each listener's app plays the clip
 *  itself, at that listener's own soundboard volume, or not at all.
 *
 *  Preparing (so the board stays calm): decode any audio file, mix to mono, resample to 24 kHz,
 *  trim leading silence and cut to 5 s, even out the loudness (-20 dB over the loudest 400 ms,
 *  peaks under -3 dB), short fades, then a 16-bit WAV. The server re-checks the result. */

export const RATE = 24000
export const MAX_MS = 5000
const TARGET_RMS = 0.1 // -20 dBFS
const PEAK_CAP = 0.708 // -3 dBFS

/** Loudest RMS over any 400 ms window, and the sample peak. */
export function loudness(x: Float32Array, rate = RATE) {
  const win = Math.max(1, Math.min(x.length, Math.round(rate * 0.4)))
  let sum = 0, best = 0, peak = 0
  for (let i = 0; i < x.length; i++) {
    const v = x[i]
    if (Math.abs(v) > peak) peak = Math.abs(v)
    sum += v * v
    if (i >= win) sum -= x[i - win] * x[i - win]
    if (i >= win - 1 && sum > best) best = sum
  }
  return { rms: Math.sqrt(Math.max(0, best) / win), peak }
}

/** Trim silence at the start (below -50 dB), cut to MAX_MS, normalize, fade in/out. Returns a new array. */
export function shapeClip(x: Float32Array, rate = RATE): Float32Array {
  let start = 0
  while (start < x.length && Math.abs(x[start]) < 0.003) start++
  const end = Math.min(x.length, start + Math.round((rate * MAX_MS) / 1000))
  const y = x.slice(start, end)
  const { rms, peak } = loudness(y, rate)
  if (peak > 0) {
    const gain = Math.min(TARGET_RMS / Math.max(rms, 1e-6), PEAK_CAP / peak)
    for (let i = 0; i < y.length; i++) y[i] *= gain
  }
  const fade = Math.min(Math.round(rate * 0.01), Math.floor(y.length / 2))
  for (let i = 0; i < fade; i++) {
    y[i] *= i / fade
    y[y.length - 1 - i] *= i / fade
  }
  return y
}

/** Mono 16-bit PCM WAV. */
export function encodeWav(x: Float32Array, rate = RATE): Uint8Array {
  const b = new Uint8Array(44 + x.length * 2)
  const v = new DataView(b.buffer)
  const str = (o: number, s: string) => { for (let i = 0; i < s.length; i++) b[o + i] = s.charCodeAt(i) }
  str(0, 'RIFF'); v.setUint32(4, 36 + x.length * 2, true); str(8, 'WAVEfmt ')
  v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true)
  v.setUint32(24, rate, true); v.setUint32(28, rate * 2, true); v.setUint16(32, 2, true); v.setUint16(34, 16, true)
  str(36, 'data'); v.setUint32(40, x.length * 2, true)
  for (let i = 0; i < x.length; i++) v.setInt16(44 + i * 2, Math.round(Math.max(-1, Math.min(1, x[i])) * 32767), true)
  return b
}

/** Any audio file -> calm 24 kHz mono WAV, ready to upload as kind=sound. */
export async function prepareClip(file: Blob): Promise<{ wav: Blob; durationMs: number }> {
  const raw = await file.arrayBuffer()
  const probe = new AudioContext()
  let decoded: AudioBuffer
  try { decoded = await probe.decodeAudioData(raw) } catch { throw new Error('Decibel can\'t read this audio file. Try MP3, OGG, WAV or FLAC.') } finally { probe.close() }
  // Mix to mono and resample in one offline render (only the first ~6 s matter).
  const len = Math.min(decoded.length, Math.ceil(decoded.sampleRate * 6))
  const off = new OfflineAudioContext(1, Math.ceil((len / decoded.sampleRate) * RATE), RATE)
  const src = off.createBufferSource()
  src.buffer = decoded
  src.connect(off.destination)
  src.start()
  const mono = (await off.startRendering()).getChannelData(0)
  const shaped = shapeClip(mono)
  if (!shaped.length || loudness(shaped).peak < 1e-4) throw new Error('This sound is silent.')
  return { wav: new Blob([encodeWav(shaped)], { type: 'audio/wav' }), durationMs: Math.round((shaped.length / RATE) * 1000) }
}

/** Plays board sounds locally. Clips are cached per file hash. */
export class SoundPlayer {
  private ctx: AudioContext | null = null
  private cache = new Map<string, Promise<AudioBuffer>>()
  private playing = new Set<AudioBufferSourceNode>()

  async play(url: string, hash: string, volume: number, sinkId = '') {
    if (volume <= 0) return
    if (!this.ctx) {
      this.ctx = new AudioContext()
      const c = this.ctx as any
      if (sinkId && c.setSinkId) await c.setSinkId(sinkId).catch(() => {})
    }
    const ctx = this.ctx
    if (ctx.state === 'suspended') await ctx.resume().catch(() => {})
    let buf = this.cache.get(hash)
    if (!buf) {
      buf = fetch(url).then((r) => r.arrayBuffer()).then((a) => ctx.decodeAudioData(a))
      this.cache.set(hash, buf)
      buf.catch(() => this.cache.delete(hash))
    }
    const src = ctx.createBufferSource()
    src.buffer = await buf
    const g = ctx.createGain()
    g.gain.value = Math.min(1, volume)
    src.connect(g).connect(ctx.destination)
    // Never more than three at once: a fourth stops the oldest (no pile-up of noise).
    if (this.playing.size >= 3) { const first = this.playing.values().next().value; first?.stop(); if (first) this.playing.delete(first) }
    this.playing.add(src)
    src.onended = () => this.playing.delete(src)
    src.start()
  }

  stopAll() { for (const s of this.playing) s.stop(); this.playing.clear() }
}

export const soundPlayer = new SoundPlayer()
