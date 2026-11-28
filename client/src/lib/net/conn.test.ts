import 'fake-indexeddb/auto'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ed25519 } from '@noble/curves/ed25519.js'
import { hexToBytes } from '@noble/hashes/utils.js'
import hs from '../../../../shared/vectors/handshake.json'
import { b64d } from './b64'
import { Connection, type ConnState } from './conn'
import { FakeWS } from './fakews'
import { Pins, memoryKV } from './pins'
import { fingerprint } from '../crypto/ident'
import { solvePow, powValid } from '../crypto/pow'

const serverPub = b64d(hs.server_pub)
const fp = fingerprint(serverPub)
const clientSeed = hexToBytes(hs.client_seed)
const keys = { priv: clientSeed, pub: ed25519.getPublicKey(clientSeed) }

const tick = () => new Promise((r) => setTimeout(r, 0))

function mk(pins: Pins, expectedFp?: string) {
  const states: ConnState[] = []
  const c = new Connection({
    hostPort: 'box:7700', keys, pins, expectedFp,
    wsFactory: (u) => new FakeWS(u) as any,
    randomBytes: () => b64d(hs.client_nonce),
    solvePow: async (ch, pub, bits) => solvePow(ch, pub, bits),
  })
  c.onState((s) => states.push(s.state))
  return { c, states }
}

async function serverHello(ws: FakeWS, pub = hs.server_pub, sig = hs.server_sig) {
  await tick()
  ws.push('server_hello', { v: 1, server_pub: pub, nonce: hs.server_nonce, sig, pow_challenge: hs.pow.challenge, pow_bits: 8, name: 'Box' })
  await tick(); await tick()
}

describe('Connection', () => {
  let pins: Pins
  beforeEach(() => { pins = new Pins(memoryKV()) })

  it('handshake vectors', async () => {
    const { c } = mk(pins, fp)
    c.connect()
    await tick()
    const ws = FakeWS.last!
    expect(ws.url).toBe('wss://box:7700/ws')
    expect(ws.sent[0]).toEqual({ t: 'hello', d: { v: 1, nonce: hs.client_nonce } })
    await serverHello(ws)
    expect(ws.sent[1].t).toBe('auth')
    expect(ws.sent[1].d.sig).toBe(hs.client_sig)
    expect(ws.sent[1].d.account_pub).toBe(hs.client_pub)
  })

  it('pins on first successful connect', async () => {
    const { c, states } = mk(pins, fp)
    c.connect({ invite: 'abc' })
    await tick()
    const ws = FakeWS.last!
    await serverHello(ws)
    const join = ws.sent[1].d.join
    expect(powValid(b64d(hs.pow.challenge), keys.pub, b64d(join.pow_nonce), 8)).toBe(true)
    ws.push('welcome', { session_token: 'tok', you: {} })
    await tick()
    expect(states).toContain('ready')
    expect(c.sessionToken).toBe('tok')
    expect(await pins.get('box:7700')).toBe(fp)
  })

  it('setup claims also solve the proof of work', async () => {
    const { c } = mk(pins, fp)
    c.connect({ setup_code: 'abc' })
    await tick()
    const ws = FakeWS.last!
    await serverHello(ws)
    expect(powValid(b64d(hs.pow.challenge), keys.pub, b64d(ws.sent[1].d.join.pow_nonce), 8)).toBe(true)
  })

  it('blocks on fingerprint mismatch', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    await pins.set('box:7700', 'F'.repeat(32))
    const { c, states } = mk(pins)
    c.connect()
    await vi.advanceTimersByTimeAsync(1)
    const ws = FakeWS.last!
    ws.push('server_hello', { v: 1, server_pub: hs.server_pub, nonce: hs.server_nonce, sig: hs.server_sig, pow_challenge: hs.pow.challenge, pow_bits: 8, name: 'Box' })
    await vi.advanceTimersByTimeAsync(1)
    expect(states.at(-1)).toBe('fp_mismatch')
    expect(c.mismatch).toEqual({ pinned: 'F'.repeat(32), got: fp })
    expect(ws.sent.length).toBe(1) // never sent auth
    const before = FakeWS.last
    await vi.advanceTimersByTimeAsync(60_000)
    expect(FakeWS.last).toBe(before) // no reconnect
    vi.useRealTimers()
  })

  it('a new invite with a different fingerprint still warns', async () => {
    await pins.set('box:7700', 'E'.repeat(32))
    const { c, states } = mk(pins, fp)
    c.connect()
    await tick()
    await serverHello(FakeWS.last!)
    expect(states.at(-1)).toBe('fp_mismatch')
    expect(await pins.get('box:7700')).toBe('E'.repeat(32))
  })

  it('rejects a bad server signature', async () => {
    const { c, states } = mk(pins, fp)
    c.connect()
    await tick()
    await serverHello(FakeWS.last!, hs.server_pub, hs.client_sig)
    expect(states.at(-1)).toBe('error')
    expect(c.error?.code).toBe('bad_server_sig')
  })

  it('requests resolve by id and errors reject', async () => {
    const { c } = mk(pins, fp)
    c.connect()
    await tick()
    const ws = FakeWS.last!
    await serverHello(ws)
    ws.push('welcome', { session_token: 't' })
    await tick()
    const p = c.request('echo', { x: 1 })
    const q = c.request('bad', {})
    const [a, b] = ws.sent.slice(2)
    ws.push('echo', { x: 1 }, a.id)
    ws.push('error', { code: 'forbidden', msg: 'no' }, b.id)
    await expect(p).resolves.toEqual({ x: 1 })
    await expect(q).rejects.toMatchObject({ code: 'forbidden' })
  })

  it('retries requests the server refused for its rate limit (they were not processed)', async () => {
    const { c } = mk(pins, fp)
    c.connect()
    await tick()
    const ws = FakeWS.last!
    await serverHello(ws)
    ws.push('welcome', { session_token: 't' })
    await tick()
    const p = c.request('webhook.list', {})
    const first = ws.sent.at(-1)
    ws.push('error', { code: 'rate_limited', msg: 'too many requests', retry_ms: 20 }, first.id)
    await new Promise((r) => setTimeout(r, 260))
    const second = ws.sent.at(-1)
    expect(second.t).toBe('webhook.list')
    expect(second.id).not.toBe(first.id)
    ws.push('webhook.list', { webhooks: [] }, second.id)
    await expect(p).resolves.toEqual({ webhooks: [] })
    expect(c.limited).toBe(1)
    // Other rate limits (a feature's own, like DM requests) are real answers: no retry.
    const q = c.request('friend.request', {})
    ws.push('error', { code: 'rate_limited', msg: 'too many requests, try again soon', retry_ms: 10 }, ws.sent.at(-1).id)
    await expect(q).rejects.toMatchObject({ code: 'rate_limited' })
  })

  it('auth error banned does not reconnect', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    const { c, states } = mk(pins, fp)
    c.connect()
    await vi.advanceTimersByTimeAsync(1)
    const ws = FakeWS.last!
    ws.push('server_hello', { v: 1, server_pub: hs.server_pub, nonce: hs.server_nonce, sig: hs.server_sig, pow_challenge: hs.pow.challenge, pow_bits: 8, name: 'Box' })
    await vi.advanceTimersByTimeAsync(1)
    ws.push('error', { code: 'banned', msg: 'bye' })
    ws.close(4001)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(FakeWS.last).toBe(ws)
    expect(c.error?.code).toBe('banned')
    expect(states.at(-1)).toBe('error')
    vi.useRealTimers()
  })

  it('close 4090 sets fp_mismatch with got', async () => {
    const factoryFps: (string | undefined)[] = []
    const states: ConnState[] = []
    const c = new Connection({
      hostPort: 'box:7700', keys, pins, expectedFp: fp,
      wsFactory: (u, f) => { factoryFps.push(f); return new FakeWS(u) as any },
      randomBytes: () => b64d(hs.client_nonce),
      solvePow: async (ch, pub, bits) => solvePow(ch, pub, bits),
    })
    c.onState((e) => states.push(e.state))
    c.connect()
    await tick()
    expect(factoryFps).toEqual([fp]) // the desktop bridge needs the invite fingerprint up front
    const other = 'ABCDEF0123456789ABCDEF0123456789'
    FakeWS.last!.onclose?.({ code: 4090, reason: other, fpMismatch: true } as any)
    await tick()
    expect(c.state).toBe('fp_mismatch')
    expect(c.mismatch).toEqual({ pinned: fp, got: other })
    await new Promise((r) => setTimeout(r, 1200))
    expect(factoryFps.length).toBe(1) // no reconnect loop after a key change
  })

  it('a server sending close code 4090 itself does not fake a key change', async () => {
    const { c } = mk(pins, fp)
    c.connect()
    await tick()
    FakeWS.last!.onclose?.({ code: 4090, reason: 'ABCDEF0123456789ABCDEF0123456789' })
    await tick()
    expect(c.state).not.toBe('fp_mismatch')
    expect(c.mismatch).toBeNull()
    c.close()
  })
})
