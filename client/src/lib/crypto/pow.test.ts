import { describe, expect, it } from 'vitest'
import hs from '../../../../shared/vectors/handshake.json'
import { b64d } from '../net/b64'
import { powValid, solvePow } from './pow'

describe('pow', () => {
  it('validates the vector and rejects the bad nonce', () => {
    expect(powValid(b64d(hs.pow.challenge), b64d(hs.client_pub), b64d(hs.pow.nonce), 8)).toBe(true)
    expect(powValid(b64d(hs.pow.challenge), b64d(hs.client_pub), b64d(hs.pow.bad_nonce), 8)).toBe(false)
  })
  it('solver finds nonce for bits=8', () => {
    const n = solvePow(b64d(hs.pow.challenge), b64d(hs.client_pub), 8)
    expect(n.length).toBe(16)
    expect(powValid(b64d(hs.pow.challenge), b64d(hs.client_pub), n, 8)).toBe(true)
  })
})
