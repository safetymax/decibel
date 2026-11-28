import { describe, it, expect } from 'vitest'
import { quickTimes, timeProblem, whenLabel, localInput } from './sendlater'

describe('send later', () => {
  it('offers this evening only when it is still ahead', () => {
    expect(quickTimes(new Date(2026, 10, 26, 14, 0)).map((q) => q.label)).toEqual(['In 1 hour', 'This evening, 20:00', 'Tomorrow, 9:00'])
    expect(quickTimes(new Date(2026, 10, 26, 19, 45)).map((q) => q.label)).toEqual(['In 1 hour', 'Tomorrow, 9:00'])
    expect(new Date(quickTimes(new Date(2026, 10, 30, 23, 0)).at(-1)!.at).getDate()).toBe(1) // tomorrow across a month end
  })
  it('checks the same limits as the server', () => {
    const now = 1_000_000_000_000
    expect(timeProblem(now + 30_000, now)).toMatch(/minute/)
    expect(timeProblem(now + 31 * 86400_000, now)).toMatch(/30 days/)
    expect(timeProblem(now + 3600_000, now)).toBe('')
    expect(timeProblem(NaN, now)).toMatch(/Pick/)
  })
  it('labels times', () => {
    const now = new Date(2026, 10, 26, 14, 0)
    expect(whenLabel(new Date(2026, 10, 26, 20, 0).getTime(), now)).toBe('today 20:00')
    expect(whenLabel(new Date(2026, 10, 27, 9, 5).getTime(), now)).toBe('tomorrow 9:05')
    expect(localInput(new Date(2026, 0, 2, 3, 4).getTime())).toBe('2026-01-02T03:04')
  })
})
