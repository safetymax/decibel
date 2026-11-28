import { describe, expect, it } from 'vitest'
import { ed25519 } from '@noble/curves/ed25519.js'
import { hexToBytes, bytesToHex } from '@noble/hashes/utils.js'
import vec from '../../../../shared/vectors/ident.json'
import { accountToken, derivePersonaSeed, fingerprint, formatFingerprint, parseAccountToken } from './ident'

describe('ident vectors', () => {
  for (const k of vec.keys) {
    it(`matches ${k.fingerprint}`, () => {
      const pub = ed25519.getPublicKey(hexToBytes(k.seed))
      expect(bytesToHex(pub)).toBe(k.pub)
      expect(fingerprint(pub)).toBe(k.fingerprint)
      expect(formatFingerprint(k.fingerprint)).toBe(k.formatted)
      expect(accountToken(pub)).toBe(k.token)
      expect(bytesToHex(parseAccountToken(k.token))).toBe(k.pub)
    })
  }
  it('rejects bad tokens', () => {
    const t = vec.keys[0].token
    for (const bad of ['xx1-' + t.slice(4), t.slice(0, -2), 'db1-', t + 'aa']) {
      expect(() => parseAccountToken(bad)).toThrow()
    }
  })
  it('derives persona seed', () => {
    const p = vec.persona
    const seed = derivePersonaSeed(hexToBytes(p.master_seed), p.server_fp)
    expect(bytesToHex(seed)).toBe(p.persona_seed)
    expect(bytesToHex(ed25519.getPublicKey(seed))).toBe(p.persona_pub)
  })
})
