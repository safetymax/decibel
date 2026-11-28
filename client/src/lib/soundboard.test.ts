import { describe, it, expect } from 'vitest'
import { loudness, shapeClip, encodeWav, RATE, MAX_MS } from './soundboard'

const sine = (ms: number, amp: number, lead = 0) => {
  const n = Math.round((RATE * ms) / 1000)
  const x = new Float32Array(lead + n)
  for (let i = 0; i < n; i++) x[lead + i] = amp * Math.sin((2 * Math.PI * 440 * i) / RATE)
  return x
}
const db = (v: number) => 20 * Math.log10(v)

describe('soundboard clips', () => {
  it('a loud clip is brought down to the calm target, with peaks under -3 dB', () => {
    const y = shapeClip(sine(1000, 1))
    const { rms, peak } = loudness(y)
    expect(db(peak)).toBeLessThanOrEqual(-2.9)
    expect(db(rms)).toBeLessThanOrEqual(-6) // peak-capped sine: RMS = peak - 3 dB
  })
  it('a quiet clip is raised, but never above the server limits (-14 dB window RMS, -0.5 dB peak)', () => {
    const y = shapeClip(sine(1000, 0.01))
    const { rms, peak } = loudness(y)
    expect(db(rms)).toBeGreaterThan(-21)
    expect(db(rms)).toBeLessThanOrEqual(-14)
    expect(db(peak)).toBeLessThanOrEqual(-0.5)
  })
  it('trims leading silence and cuts to 5 seconds', () => {
    const y = shapeClip(sine(7000, 0.3, RATE)) // 1 s of silence, then 7 s
    expect(y.length).toBe((RATE * MAX_MS) / 1000)
    expect(Math.abs(y[Math.round(RATE * 0.02)])).toBeGreaterThan(0) // sound starts right away
  })
  it('encodes a mono 16-bit WAV the server accepts', () => {
    const w = encodeWav(new Float32Array([0, 0.5, -0.5]))
    const v = new DataView(w.buffer)
    expect(String.fromCharCode(...w.slice(0, 4))).toBe('RIFF')
    expect(v.getUint16(22, true)).toBe(1) // mono
    expect(v.getUint32(24, true)).toBe(RATE)
    expect(v.getUint16(34, true)).toBe(16)
    expect(v.getInt16(46, true)).toBe(16384)
    expect(w.length).toBe(44 + 6)
  })
})
