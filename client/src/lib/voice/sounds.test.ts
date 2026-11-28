import { describe, expect, it } from 'vitest'
import { plan, SOUND_SETS, CUES } from './sounds'

describe('sound sets', () => {
  for (const [id, set] of Object.entries(SOUND_SETS)) {
    describe(id, () => {
      it('stays calm: no sharp attack, short, no piercing highs', () => {
        expect(set.attack).toBeGreaterThanOrEqual(0.01)
        expect(set.attack + set.decay).toBeLessThanOrEqual(0.7)
        for (const cue of CUES) {
          const p = plan(cue, id, 0.06)!
          expect(p.length).toBeLessThan(1)
          for (const n of p.notes) for (const v of n.voices) {
            expect(v.freq).toBeGreaterThan(100)
            // Above ~2.5 kHz only quiet overtones, and the low-pass trims them further.
            if (v.freq > 2500) expect(v.gain).toBeLessThan(0.01)
          }
        }
      })
      it('is never louder than the volume asked for', () => {
        for (const cue of CUES) {
          const p = plan(cue, id, 0.06)!
          for (const n of p.notes) expect(n.voices.reduce((a, v) => a + v.gain, 0)).toBeLessThanOrEqual(0.0600001)
        }
      })
      it('keeps the meaning: join rises, leave falls', () => {
        const up = plan('join', id, 0.06)!.notes.map((n) => n.voices[0].freq)
        const down = plan('leave', id, 0.06)!.notes.map((n) => n.voices[0].freq)
        expect(up[1]).toBeGreaterThan(up[0])
        expect(down[1]).toBeLessThan(down[0])
      })
    })
  }
  it('unknown set falls back to soft, unknown cue plays nothing', () => {
    expect(plan('join', 'nope', 0.06)!.set).toBe(SOUND_SETS.soft)
    expect(plan('nope', 'soft', 0.06)).toBeNull()
  })
})
