import { describe, expect, it } from 'vitest'
import { rank, score } from './switcher'

const it_ = (label: string, detail = '', unread = false) => ({ id: label, label, detail, kind: 'channel' as const, unread, go: () => {} })

describe('quick switcher', () => {
  it('prefers prefix, then word start, then letters in order', () => {
    expect(score('gen', 'general')).toBeGreaterThan(score('gen', 'the-gen'))
    expect(score('gen', 'the-gen')).toBeGreaterThan(score('gen', 'oxygen'))
    expect(score('gnrl', 'general')).toBeGreaterThan(-1)
    expect(score('xyz', 'general')).toBe(-1)
  })
  it('ranks and limits; empty query puts unread first', () => {
    const items = [it_('random'), it_('general', 'Decibel Test', true), it_('gaming')]
    expect(rank('ga', items).map((i) => i.label)).toEqual(['gaming', 'general'])
    expect(rank('', items)[0].label).toBe('general')
    expect(rank('decibel', items).map((i) => i.label)).toEqual(['general'])
  })
})
