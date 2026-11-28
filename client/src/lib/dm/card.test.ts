import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { keyPairFromSeed } from '../crypto/keys'
import { accountToken } from '../crypto/ident'
import { canonical, cardDevices, cardOk, makeCard, makePayload, mergeDevices, payloadOk, signDoc } from './card'
import { loadOlm } from './olm'

const alice = keyPairFromSeed(new Uint8Array(32).fill(1))
const bob = keyPairFromSeed(new Uint8Array(32).fill(2))

describe('signed DM documents', () => {
  it('canonical JSON sorts keys and drops undefined', () => {
    expect(canonical({ b: 1, a: [{ d: 2, c: undefined }] })).toBe('{"a":[{"d":2}],"b":1}')
  })
  it('cards and payloads verify, tampering fails', () => {
    const c = makeCard(alice, [{ id: 'd1', curve: 'cv', ed: 'ed' }])
    expect(cardOk(c, accountToken(alice.pub))).toBe(true)
    expect(cardOk({ ...c, devices: [{ id: 'd1', curve: 'evil', ed: 'ed' }] } as any)).toBe(false)
    expect(cardOk(c, accountToken(bob.pub))).toBe(false)
    const p = makePayload(alice, { k: 'msg', id: 'm1', ts: 1, text: 'hi' })
    expect(payloadOk(p)).toBe(true)
    expect(payloadOk({ ...p, text: 'changed' })).toBe(false)
    expect(payloadOk({ ...p, from: accountToken(bob.pub) })).toBe(false)
  })
})

describe('olm wasm', () => {
  it('runs a session in Node', async () => {
    const olm = await loadOlm(readFileSync(new URL('./olm/decibel_olm_bg.wasm', import.meta.url)))
    const a = new olm.Device(), b = new olm.Device()
    const otk = JSON.parse(b.new_one_time_keys(1))[0].key
    b.mark_published()
    const s = a.outbound(b.curve25519(), otk)
    const m = JSON.parse(s.encrypt('secret'))
    const ib = b.inbound(a.curve25519(), m.body)
    expect(ib.plaintext).toBe('secret')
    const bs = ib.session()
    const r = JSON.parse(bs.encrypt('back'))
    expect(s.decrypt(r.type, r.body)).toBe('back')
  })
})

import { encodeFriendLink, decodeFriendLink, isFriendLink } from './dm.svelte'
describe('friend links', () => {
  it('round-trip and reject junk', () => {
    const l = { a: accountToken(alice.pub), n: 'Alice', r: [{ host: 'h:1', fp: 'F', mailbox: 'm', token: 't' }], x: 5 }
    const s = encodeFriendLink(l)
    expect(isFriendLink(s)).toBe(true)
    expect(decodeFriendLink(s)).toEqual(l)
    expect(() => decodeFriendLink('decibel://friend#xyz')).toThrow()
    expect(() => decodeFriendLink('https://evil')).toThrow()
  })

  it('reads old one-device cards and merges devices', () => {
    const old = signDoc(alice, { v: 1 as const, account: accountToken(alice.pub), device: { id: 'old', curve: 'c0', ed: 'e0' }, at: 1000 })
    expect(cardOk(old as any, accountToken(alice.pub))).toBe(true)
    expect(cardDevices(old as any).map((d) => d.id)).toEqual(['old'])
    const now = 1_000_000_000_000
    const two = makeCard(alice, [{ id: 'pc', curve: 'c1', ed: 'e1', at: now - 1000 }, { id: 'gone', curve: 'c2', ed: 'e2', at: now - 100 * 86400_000 }], ['revoked1'])
    const m = mergeDevices(two, { id: 'laptop', curve: 'c3', ed: 'e3' }, now)
    expect(m.devices.map((d) => d.id).sort()).toEqual(['laptop', 'pc']) // stale one dropped
    expect(m.revoked).toEqual(['revoked1'])
    const withRevoked = makeCard(alice, [{ id: 'revoked1', curve: 'x', ed: 'y', at: now }], ['revoked1'])
    expect(mergeDevices(withRevoked, { id: 'me', curve: 'c', ed: 'e' }, now).devices.map((d) => d.id)).toEqual(['me'])
  })
})
