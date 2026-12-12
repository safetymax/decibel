import { describe, expect, it } from 'vitest'
import { utf8ToBytes } from '@noble/hashes/utils.js'
import { keyPairFromSeed, verify, concat } from '../crypto/keys'
import { accountToken } from '../crypto/ident'
import { b64d } from '../net/b64'
import { buildProfile, PROFILE_CTX, readProfile } from './profiles'

const k = keyPairFromSeed(new Uint8Array(32).fill(5))

describe('profile signing', () => {
  it('profile signed per server_fp', () => {
    const a = buildProfile(k, 'A'.repeat(32), { name: 'Max', accent: '#ff8800', bio: 'hi' }, 1000)
    const b = buildProfile(k, 'B'.repeat(32), { name: 'Max', accent: '#ff8800', bio: 'hi' }, 1000)
    expect(JSON.parse(a.doc).server_fp).toBe('A'.repeat(32))
    expect(a.doc).not.toBe(b.doc)
    expect(verify(k.pub, concat(PROFILE_CTX, utf8ToBytes(a.doc)), b64d(a.sig))).toBe(true)
    expect(readProfile(accountToken(k.pub), a.doc, a.sig, 'A'.repeat(32))?.name).toBe('Max')
    expect(readProfile(accountToken(k.pub), a.doc, a.sig, 'B'.repeat(32))).toBeNull()
  })
  it('omits empty optional fields', () => {
    const p = buildProfile(k, 'A'.repeat(32), { name: 'Max', accent: '#ff8800', bio: '', status: '' }, 1)
    expect(p.doc).toBe(`{"accent":"#ff8800","name":"Max","server_fp":"${'A'.repeat(32)}","updated_at":1,"v":1}`)
  })
})

describe('moth decoration', () => {
  it('a moth alone, or with a frame, survives building and reading the signed profile', async () => {
    const tok = accountToken(k.pub)
    for (const decoration of [{ moth: 'rosie' as const }, { style: 'ring' as const, moth: 'dusk' as const }]) {
      const { doc, sig } = buildProfile(k, 'A'.repeat(32), { name: 'Lea', accent: '#ff8069', decoration })
      expect(readProfile(tok, doc, sig, 'A'.repeat(32))?.decoration?.moth).toBe(decoration.moth)
    }
  })
  it('an unknown moth is dropped when reading', async () => {
    const { sanitizeExtras } = await import('./profiles')
    const p = sanitizeExtras({ name: 'x', decoration: { moth: 'butterfly' as any } } as any)
    expect(p.decoration?.moth).toBeUndefined()
  })
})
