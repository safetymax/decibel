import { describe, it, expect } from 'vitest'
import { netQuality, NetReporter } from './voice.svelte'

describe('voice connection quality', () => {
  it('buckets ping and loss', () => {
    expect(netQuality(undefined)).toBe('')
    expect(netQuality(40, 0)).toBe('good')
    expect(netQuality(150, 0)).toBe('weak')
    expect(netQuality(60, 2)).toBe('weak')
    expect(netQuality(300, 0)).toBe('bad')
    expect(netQuality(60, 8)).toBe('bad')
  })
  it('reports a change only after it held for two samples, and never repeats', () => {
    const r = new NetReporter()
    expect(r.feed('good')).toBeNull()
    expect(r.feed('weak')).toBeNull() // one spike: not yet
    expect(r.feed('good')).toBeNull()
    expect(r.feed('weak')).toBeNull()
    expect(r.feed('weak')).toBe('weak')
    expect(r.feed('weak')).toBeNull()
    expect(r.feed('good')).toBeNull()
    expect(r.feed('good')).toBe('good')
    expect(r.feed('')).toBeNull()
  })
})
