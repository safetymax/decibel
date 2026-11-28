import { describe, it, expect } from 'vitest'
import { clampInputGain, DEFAULT_ENGINE } from './engine'
import { softKnee } from './browser'

describe('input volume (mic boost)', () => {
  it('defaults to 100% and clamps to 25..400%', () => {
    expect(DEFAULT_ENGINE.inputGain).toBe(1)
    expect(clampInputGain(undefined)).toBe(1)
    expect(clampInputGain(0)).toBe(1)
    expect(clampInputGain(NaN)).toBe(1)
    expect(clampInputGain(9)).toBe(4)
    expect(clampInputGain(0.1)).toBe(0.25)
    expect(clampInputGain(2)).toBe(2)
  })
  it('soft knee leaves normal levels alone and keeps peaks under full scale', () => {
    expect(softKnee(0.5)).toBe(0.5)
    expect(softKnee(-0.9)).toBeCloseTo(-0.9)
    expect(softKnee(4)).toBeLessThanOrEqual(1)
    expect(softKnee(4)).toBeGreaterThan(0.99)
    expect(softKnee(1.2)).toBeGreaterThan(softKnee(1.0))
  })
})
