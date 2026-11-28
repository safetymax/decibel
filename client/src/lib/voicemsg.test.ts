import { describe, it, expect } from 'vitest'
import { resample, level, encodeVoice, parseWav, peaks, fmtDur, durFromSize, VOICE_RATE, VOICE_MAX_MS } from './voicemsg'

const tone = (n: number, rate: number, amp = 0.2) => Float32Array.from({ length: n }, (_, i) => amp * Math.sin((2 * Math.PI * 220 * i) / rate))

describe('voice messages', () => {
  it('resamples 48 kHz to 16 kHz', () => {
    expect(resample(tone(48000, 48000), 48000).length).toBe(16000)
    const same = tone(100, 16000); expect(resample(same, 16000)).toBe(same)
  })
  it('levels gently: quiet up to +12 dB, peaks under -1 dB, silence untouched', () => {
    const quiet = level(tone(1000, 16000, 0.01))
    expect(Math.max(...quiet)).toBeCloseTo(0.04, 2)
    const loud = level(tone(1000, 16000, 1))
    expect(Math.max(...loud)).toBeLessThanOrEqual(0.9)
    expect(level(new Float32Array(10))[0]).toBe(0)
  })
  it('round-trips through a WAV and cuts at 2 minutes', () => {
    const wav = encodeVoice(tone(48000, 48000), 48000)
    const p = parseWav(wav)!
    expect(p.rate).toBe(VOICE_RATE); expect(p.samples.length).toBe(16000); expect(p.channels).toBe(1)
    expect(durFromSize(wav.length)).toBeCloseTo(1000, 0)
    const long = encodeVoice(new Float32Array(16000 * 130), 16000)
    expect(durFromSize(long.length)).toBe(VOICE_MAX_MS)
  })
  it('rejects things that are not 16-bit WAVs', () => {
    expect(parseWav(new Uint8Array(10))).toBeNull()
    expect(parseWav(new TextEncoder().encode('x'.repeat(60)))).toBeNull()
  })
  it('draws n bars between 0 and 1', () => {
    const p = peaks(Int16Array.from([0, 100, 0, 30000, 0, 50]), 3)
    expect(p.length).toBe(3); expect(Math.max(...p)).toBe(1); expect(Math.min(...p)).toBeGreaterThan(0)
    expect(peaks(new Int16Array(0), 4)).toEqual([0, 0, 0, 0])
  })
  it('formats durations', () => { expect(fmtDur(7000)).toBe('0:07'); expect(fmtDur(102_000)).toBe('1:42') })
})
