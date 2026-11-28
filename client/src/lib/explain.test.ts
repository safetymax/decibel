import { describe, expect, it } from 'vitest'
import { EXPLAIN } from './explain'

describe('explainers', () => {
  it('every entry says what, how, and stays short and plain', () => {
    for (const [k, e] of Object.entries(EXPLAIN)) {
      expect(e.title, k).toBeTruthy()
      expect(e.what.length, k).toBeLessThan(220)
      expect(e.how.length, k).toBeLessThan(300)
      expect(`${e.what} ${e.how} ${e.safe ?? ''}`, k).not.toMatch(/\b(Olm|Ed25519|X25519|AES|SHA|TLS|NAT)\b/)
    }
  })
})
