/** Voice messages: recorded in the app, sent as one 16 kHz mono 16-bit WAV (plays everywhere, also in
 *  the Linux app's WebKitGTK, unlike webm/opus), marked kind "voice" on the attachment. The player
 *  draws its waveform from the WAV itself, so nothing extra has to be trusted or stored.
 *  Pure helpers here (vitest: voicemsg.test.ts); recording lives in voicerec.svelte.ts. */
import { encodeWav } from './soundboard'

export const VOICE_RATE = 16000
export const VOICE_MAX_MS = 120_000
export const VOICE_MIN_MS = 500
export const VOICE_NAME = 'Voice message.wav'

/** Linear-interpolating resample to 16 kHz (speech only, so no fancy filter needed). */
export function resample(x: Float32Array, from: number, to = VOICE_RATE): Float32Array {
  if (from === to) return x
  const n = Math.floor((x.length * to) / from), out = new Float32Array(n), step = from / to
  // a light box filter before downsampling keeps hiss from folding into the speech band
  const k = Math.max(1, Math.floor(step))
  for (let i = 0; i < n; i++) {
    const p = i * step, j = Math.floor(p)
    let s = 0, c = 0
    for (let t = 0; t < k && j + t < x.length; t++) { s += x[j + t]; c++ }
    out[i] = c ? s / c : 0
  }
  return out
}

/** Gentle leveling: quiet recordings get up to +12 dB, peaks stay under -1 dB. Never louder than that. */
export function level(x: Float32Array): Float32Array {
  let peak = 0
  for (let i = 0; i < x.length; i++) peak = Math.max(peak, Math.abs(x[i]))
  if (peak < 1e-4) return x
  const g = Math.min(4, 0.89 / peak)
  if (Math.abs(g - 1) < 0.01) return x
  const out = new Float32Array(x.length)
  for (let i = 0; i < x.length; i++) out[i] = x[i] * g
  return out
}

/** Recorded samples (any rate) -> the WAV to upload. Cut to the 2 minute limit. */
export function encodeVoice(x: Float32Array, rate: number): Uint8Array {
  let y = level(resample(x, rate))
  if (y.length > (VOICE_RATE * VOICE_MAX_MS) / 1000) y = y.subarray(0, (VOICE_RATE * VOICE_MAX_MS) / 1000)
  return encodeWav(y, VOICE_RATE)
}

/** Read a 16-bit PCM WAV (mono or the first channel of stereo). null if it isn't one. */
export function parseWav(b: Uint8Array): { rate: number; samples: Int16Array; channels: number } | null {
  if (b.length < 44) return null
  const v = new DataView(b.buffer, b.byteOffset, b.byteLength)
  const tag = (o: number) => String.fromCharCode(b[o], b[o + 1], b[o + 2], b[o + 3])
  if (tag(0) !== 'RIFF' || tag(8) !== 'WAVE') return null
  let o = 12, rate = 0, channels = 1, bits = 0
  while (o + 8 <= b.length) {
    const id = tag(o), len = v.getUint32(o + 4, true)
    if (id === 'fmt ') { channels = v.getUint16(o + 10, true); rate = v.getUint32(o + 12, true); bits = v.getUint16(o + 22, true) }
    if (id === 'data') {
      if (bits !== 16 || !rate || !channels) return null
      const n = Math.floor(Math.min(len, b.length - o - 8) / 2 / channels)
      const s = new Int16Array(n)
      for (let i = 0; i < n; i++) s[i] = v.getInt16(o + 8 + i * 2 * channels, true)
      return { rate, samples: s, channels }
    }
    o += 8 + len + (len & 1)
  }
  return null
}

/** n bars (0..1) of the loudest sample per slice, with a square-root curve so quiet speech still shows. */
export function peaks(s: Int16Array, n = 48): number[] {
  const out: number[] = []
  if (!s.length) return new Array(n).fill(0)
  const per = s.length / n
  let max = 1
  for (let i = 0; i < n; i++) {
    let m = 0
    for (let j = Math.floor(i * per); j < Math.min(s.length, Math.floor((i + 1) * per)); j++) m = Math.max(m, Math.abs(s[j]))
    out.push(m); max = Math.max(max, m)
  }
  return out.map((m) => Math.sqrt(m / max))
}

/** "0:07", "1:42" */
export function fmtDur(ms: number): string {
  const t = Math.max(0, Math.round(ms / 1000))
  return `${Math.floor(t / 60)}:${String(t % 60).padStart(2, '0')}`
}

/** Duration of a 16 kHz mono 16-bit WAV from its byte size (for the label before it is loaded). */
export function durFromSize(size: number): number { return Math.max(0, ((size - 44) / 2 / VOICE_RATE) * 1000) }
