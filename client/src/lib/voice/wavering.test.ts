import { describe, expect, it } from 'vitest'
import { ringBars, easeAmp, dbToAmp, ringGeometry } from './wavering'

describe('waveform ring', () => {
  it('draws nothing when quiet', () => {
    expect(ringBars(0, 1, 36, 30, 10)).toEqual([])
  })
  it('bars start on the ring and never exceed the max length', () => {
    for (let t = 0; t < 5; t += 0.37) {
      for (const [x1, y1, x2, y2] of ringBars(1, t, 36, 30, 10)) {
        expect(Math.hypot(x1, y1)).toBeCloseTo(30, 5)
        const len = Math.hypot(x2, y2) - 30
        expect(len).toBeGreaterThan(0)
        expect(len).toBeLessThanOrEqual(10 + 1e-9)
      }
    }
  })
  it('varies the bar lengths (reads as a voice, not a sun)', () => {
    const lens = ringBars(1, 2, 36, 30, 10).map(([x1, y1, x2, y2]) => Math.hypot(x2, y2) - Math.hypot(x1, y1))
    expect(Math.max(...lens) - Math.min(...lens)).toBeGreaterThan(4)
  })
  it('eases smoothly: no jump in one frame', () => {
    const a = easeAmp(0, 1, 16)
    expect(a).toBeGreaterThan(0)
    expect(a).toBeLessThan(0.25)
    expect(easeAmp(1, 0, 16)).toBeGreaterThan(0.85) // fades out slower than it comes in
  })
  it('maps dB and sizes', () => {
    expect(dbToAmp(-100)).toBe(0)
    expect(dbToAmp(0)).toBe(1)
    expect(ringGeometry(22).n).toBe(20)
    expect(ringGeometry(72).maxLen).toBeCloseTo(17.28)
  })
})
