import { describe, expect, it } from 'vitest'
import { pickMoth, mothSvg, isLight } from './mascot'

describe('moth mascot', () => {
  it('auto: Rosie on dark themes, Dusk on light', () => {
    expect(pickMoth(undefined, false)).toBe('rosie')
    expect(pickMoth('auto', true)).toBe('dusk')
    expect(pickMoth('luna', true)).toBe('luna')
    expect(pickMoth('off', false)).toBeNull()
  })
  it('draws every moth in every pose as a self-contained SVG', () => {
    for (const id of ['rosie', 'luna', 'dusk', 'mark'] as const) for (const pose of ['hello', 'listening', 'voice', 'caughtup', 'asleep', 'curious', 'perched', 'lost', 'hurt'] as const) {
      const s = mothSvg(id, pose, 96)
      expect(s.startsWith('<svg')).toBe(true)
      expect(s).not.toMatch(/<script|on\w+=|href=/i)
      expect(s).toContain('width="96"')
    }
  })
  it('gradient ids differ between moths on one page', () => {
    const ids = [mothSvg('luna', 'hello', 64), mothSvg('luna', 'hello', 64)].map((s) => /id="(m\w+)f"/.exec(s)?.[1])
    expect(ids[0]).not.toBe(ids[1])
  })
  it('keeps Night Rosie independent of document IDs and simplifies small decorations', () => {
    const large = mothSvg('rosie', 'hello', 96)
    expect(large).toContain('viewBox="0 0 480 372"')
    expect(large).not.toContain(' id=')
    expect(mothSvg('rosie', 'hello', 32).length).toBeLessThan(large.length)
    expect(mothSvg('rosie', 'hello', 32)).toEqual(mothSvg('rosie', 'curious', 32))
  })
  it('knows light colors', () => {
    expect(isLight('#f2f0f8')).toBe(true)
    expect(isLight('#1f1c29')).toBe(false)
    expect(isLight(undefined)).toBe(false)
  })
})

describe('seasonal touches', () => {
  it('maps months to seasons (summer has none)', async () => {
    const { seasonOf } = await import('./mascot')
    expect(seasonOf(new Date(2026, 11, 1))).toBe('winter')
    expect(seasonOf(new Date(2027, 1, 28))).toBe('winter')
    expect(seasonOf(new Date(2027, 3, 10))).toBe('spring')
    expect(seasonOf(new Date(2027, 6, 10))).toBeNull()
    expect(seasonOf(new Date(2026, 9, 31))).toBe('autumn')
  })
  it('adds the touch only when asked, and never to Mark', async () => {
    const { mothSvg } = await import('./mascot')
    const plain = mothSvg('rosie', 'hello', 64)
    const winter = mothSvg('rosie', 'hello', 64, false, 'winter')
    expect(winter.length).toBeGreaterThan(plain.length)
    expect(mothSvg('luna', 'hello', 64, false, 'winter')).toContain('#ff8f7e') // Luna's scarf is coral, not blue on blue
    expect(mothSvg('mark', 'hello', 64, false, 'winter')).toBe(mothSvg('mark', 'hello', 64))
  })
})
