import { describe, it, expect } from 'vitest'
import { ClipBuffer } from './clipbuffer'

describe('clip buffer', () => {
  it('keeps the header and only the last N seconds', () => {
    const b = new ClipBuffer<string>(3)
    expect(b.parts()).toBeNull()
    b.push('H', 0)
    for (let i = 1; i <= 10; i++) b.push('c' + i, i * 1000)
    expect(b.parts()).toEqual(['H', 'c7', 'c8', 'c9', 'c10'])
    expect(b.covered(10000)).toBe(3)
  })
  it('clears', () => { const b = new ClipBuffer<string>(3); b.push('H', 0); b.clear(); expect(b.parts()).toBeNull() })
})
