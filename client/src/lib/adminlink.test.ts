import { describe, expect, it } from 'vitest'
import { utf8ToBytes } from '@noble/hashes/utils.js'
import { adminLink, loginMessage } from './adminlink'
import { keyPairFromSeed, verify } from './crypto/keys'
import { parseAccountToken } from './crypto/ident'

describe('adminLink', () => {
  it('signs a short-lived link the server can check', () => {
    const k = keyPairFromSeed(new Uint8Array(32).fill(7))
    const link = adminLink('https://srv.example:7700', 'ABCD', k, 1_000_000)
    expect(link.startsWith('https://srv.example:7700/admin/#login=')).toBe(true)
    const [token, exp, nonce, sig] = link.split('#login=')[1].split('.')
    expect(Number(exp)).toBe(1_090_000)
    expect(nonce).toMatch(/^[0-9a-f]{32}$/)
    expect(parseAccountToken(token)).toEqual(k.pub)
    const raw = Uint8Array.from(atob(sig.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))
    expect(verify(k.pub, utf8ToBytes(loginMessage('ABCD', 1_090_000, nonce)), raw)).toBe(true)
    expect(verify(k.pub, utf8ToBytes(loginMessage('OTHER', 1_090_000, nonce)), raw)).toBe(false)
  })
})
