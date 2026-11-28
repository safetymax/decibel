import { describe, expect, it } from 'vitest'
import { fromLocalInput, isLive, isOver, relative, toLocalInput, upcoming, when } from './events'

const ev = (starts_at: number, ends_at = 0) => ({ id: 1, title: 't', description: '', starts_at, ends_at, channel_id: null, creator: 'x', going: [] })

describe('events helpers', () => {
  const now = new Date(2026, 10, 24, 18, 0).getTime()
  it('live, over, relative', () => {
    expect(relative(ev(now + 25 * 60_000), now)).toBe('in 25 min')
    expect(relative(ev(now + 3 * 3600_000), now)).toBe('in 3 h')
    expect(isLive(ev(now - 60_000), now)).toBe(true)
    expect(isOver(ev(now - 2 * 3600_000), now)).toBe(true)
    expect(isLive(ev(now - 2 * 3600_000, now + 60_000), now)).toBe(true)
    expect(relative(ev(now - 2 * 3600_000), now)).toBe('ended')
  })
  it('today / tomorrow', () => {
    expect(when(now + 2 * 3600_000, now, 'en-GB')).toBe('Today 20:00')
    expect(when(now + 24 * 3600_000, now, 'en-GB')).toBe('Tomorrow 18:00')
  })
  it('local input round trip', () => {
    expect(fromLocalInput(toLocalInput(now))).toBe(now)
  })
})

describe('upcoming (Home "Coming up")', () => {
  const ev = (id: number, starts_at: number, ends_at = 0) => ({ id, title: 't' + id, description: '', starts_at, ends_at, channel_id: null, creator: 'x', going: [] })
  const H = 3600_000, now = 1_000_000_000_000
  it('keeps live and next-7-days events from all servers, soonest first, at most 5', () => {
    const a = { name: 'a', events: [ev(1, now + 3 * H), ev(2, now - 2 * H), ev(3, now - 30 * 60_000), ev(4, now + 8 * 24 * H)] }
    const b = { name: 'b', events: [ev(5, now + H), ev(6, now + 2 * H, now + 3 * H)] }
    const ids = upcoming([a, b], now).map((x) => x.e.id)
    expect(ids).toEqual([3, 5, 6, 1]) // 2 is over (no end = 1 h), 4 is too far away
    expect(upcoming([a, b], now)[0].s.name).toBe('a')
    expect(upcoming([{ events: Array.from({ length: 9 }, (_, i) => ev(i, now + i * H)) }], now)).toHaveLength(5)
  })
})
