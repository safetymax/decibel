import { describe, it, expect } from 'vitest'
import { moveTarget, moveNote } from './move'

describe('server moves', () => {
  it('accepts host:port that differs from now', () => {
    expect(moveTarget('New.Example.org:7700', 'old.example.org:7700')).toBe('new.example.org:7700')
    expect(moveTarget('[fd7a::1]:7700', 'a:1')).toBe('[fd7a::1]:7700')
  })
  it('rejects junk, the same address and bad ports', () => {
    for (const bad of ['', 'old.example.org:7700', 'no-port', 'http://x:1', 'x:0', 'x:99999', 'a b:1', 42, null]) expect(moveTarget(bad, 'old.example.org:7700')).toBeNull()
  })
  it('explains every outcome', () => {
    expect(moveNote('Club', 'n:1', 'mismatch')).toMatch(/did not switch/)
    expect(moveNote('Club', 'n:1', 'moved')).toMatch(/switched/)
  })
})
