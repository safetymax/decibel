import { utf8ToBytes } from '@noble/hashes/utils.js'
import { fingerprint } from '../crypto/ident'
import { concat, sign, verify, type KeyPair } from '../crypto/keys'
import { b64d, b64e } from './b64'
import type { Pins } from './pins'

export type ConnState = 'idle' | 'connecting' | 'verifying' | 'joining' | 'ready' | 'fp_mismatch' | 'error' | 'closed'

export interface JoinRequest { invite?: string; password?: string; accept_rules?: boolean; setup_code?: string }
export interface ProtoError { code: string; msg?: string; retry_ms?: number }
export interface StateEvent { state: ConnState; error?: ProtoError; powProgress?: number }

export interface ConnOptions {
  hostPort: string
  keys: KeyPair
  pins: Pins
  /** Fingerprint from the invite; if absent the pin is used. */
  expectedFp?: string
  /** Opens the socket; gets the invite fingerprint (the desktop bridge checks TLS against it). */
  wsFactory?: (url: string, fp: string | undefined) => WebSocket
  randomBytes?: (n: number) => Uint8Array
  solvePow: (challenge: Uint8Array, pub: Uint8Array, bits: number, onProgress?: (f: number) => void) => Promise<Uint8Array>
  /** Use ws:// (only for loopback dev servers). */
  insecure?: boolean
  /** Courier: not a member, only delivers sealed DM envelopes (keys should be throwaway). */
  courier?: boolean
  /** Don't reconnect after the connection ends (couriers). */
  noReconnect?: boolean
}

const SERVER_CTX = utf8ToBytes('decibel-server-auth-v1\x00')
const CLIENT_CTX = utf8ToBytes('decibel-client-auth-v1\x00')
const FATAL = new Set(['too_many', 'banned', 'bad_sig', 'bad_server_sig', 'not_member', 'invite_required', 'bad_invite', 'bad_password', 'bad_pow', 'rules', 'raid_lock', 'kicked'])

/** One authenticated connection to one server, with fingerprint pinning and auto-reconnect. */
export class Connection {
  state: ConnState = 'idle'
  error: ProtoError | null = null
  mismatch: { pinned: string; got: string } | null = null
  sessionToken = ''
  welcome: any = null
  serverName = ''
  private ws: WebSocket | null = null
  private nextId = 1
  private pending = new Map<number, { res: (v: any) => void; rej: (e: ProtoError) => void }>()
  private handlers = new Map<string, Set<(d: any) => void>>()
  private stateFns = new Set<(e: StateEvent) => void>()
  private backoff = 1000
  private timer: ReturnType<typeof setTimeout> | null = null
  private stopped = false
  private join: JoinRequest | undefined
  readonly recent: string[] = []

  constructor(private o: ConnOptions) {}

  get hostPort() { return this.o.hostPort }

  onState(fn: (e: StateEvent) => void) { this.stateFns.add(fn); return () => { this.stateFns.delete(fn) } }
  on(t: string, fn: (d: any) => void) {
    if (!this.handlers.has(t)) this.handlers.set(t, new Set())
    this.handlers.get(t)!.add(fn)
    return () => { this.handlers.get(t)?.delete(fn) }
  }

  private set(state: ConnState, extra: Partial<StateEvent> = {}) {
    this.state = state
    this.stateFns.forEach((f) => f({ state, error: this.error ?? undefined, ...extra }))
  }

  connect(join?: JoinRequest) {
    this.join = join
    this.stopped = false
    this.open()
  }

  /** Skip the backoff wait and try again now (the "Try now" button). No-op while connected. */
  retryNow() {
    if (this.stopped || this.state === 'ready' || this.state === 'connecting') return
    if (this.timer) clearTimeout(this.timer)
    this.timer = null
    this.backoff = 1000
    this.open()
  }

  close() {
    this.stopped = true
    if (this.timer) clearTimeout(this.timer)
    this.ws?.close(1000)
    this.set('closed')
  }

  private open() {
    this.error = null
    this.set('connecting')
    const url = `${this.o.insecure ? 'ws' : 'wss'}://${this.o.hostPort}/ws`
    const ws = (this.o.wsFactory ?? ((u) => new WebSocket(u)))(url, this.o.expectedFp)
    this.ws = ws
    const rnd = this.o.randomBytes ?? ((n) => crypto.getRandomValues(new Uint8Array(n)))
    const nonce = rnd(32)
    let phase: 'hello' | 'auth' | 'ready' = 'hello'
    ws.onopen = () => this.raw('hello', { v: 1, nonce: b64e(nonce) })
    ws.onmessage = async (ev) => {
      let f: { t: string; id?: number; d: any }
      try { f = JSON.parse(ev.data as string) } catch { return }
      this.note('in ' + f.t)
      if (phase === 'hello' && f.t === 'server_hello') {
        phase = 'auth'
        await this.onServerHello(f.d, nonce)
        return
      }
      if (phase === 'auth') {
        if (f.t === 'welcome') {
          phase = 'ready'
          this.backoff = 1000
          this.sessionToken = f.d.session_token
          this.welcome = f.d
          await this.o.pins.set(this.o.hostPort, this.fpSeen!)
          this.join = undefined // joined: reconnects authenticate as a member
          this.set('ready')
          this.emit('welcome', f.d)
        } else if (f.t === 'error') {
          this.fail(f.d)
        }
        return
      }
      if (f.id && this.pending.has(f.id)) {
        const p = this.pending.get(f.id)!
        this.pending.delete(f.id)
        if (f.t === 'error') p.rej(f.d)
        else p.res(f.d)
        return
      }
      this.emit(f.t, f.d)
    }
    ws.onclose = (e) => {
      if (this.ws !== ws) return
      for (const p of this.pending.values()) p.rej({ code: 'closed' })
      this.pending.clear()
      if (e.code === 4003) this.error = { code: 'kicked', msg: e.reason }
      // 4029: this account opened too many connections and this was the oldest: stay closed (no ping-pong).
      if (e.code === 4029) this.error = { code: 'too_many', msg: 'Closed because this account is open in too many places. Reload to use it here again.' }
      if ((e as { fpMismatch?: boolean }).fpMismatch && e.reason) {
        // Desktop bridge: TLS showed a different server key than the invite's. Same warning as a
        // changed key in the handshake; no reconnect until the user decides.
        this.mismatch = { pinned: this.o.expectedFp ?? '', got: e.reason }
        this.set('fp_mismatch')
        return
      }
      if (this.stopped || this.o.noReconnect || this.state === 'fp_mismatch' || (this.error && FATAL.has(this.error.code))) {
        if (this.state !== 'fp_mismatch' && this.state !== 'closed') this.set(this.error ? 'error' : 'closed')
        return
      }
      this.set('connecting')
      this.timer = setTimeout(() => this.open(), this.backoff)
      this.backoff = Math.min(this.backoff * 2, 30_000)
    }
  }

  private fpSeen: string | null = null
  /** Set only by acceptNewFingerprint(): the user explicitly confirmed a key change. */
  private acceptedFp: string | null = null

  private async onServerHello(d: any, cNonce: Uint8Array) {
    this.set('verifying')
    const spub = b64d(d.server_pub), sNonce = b64d(d.nonce)
    if (!verify(spub, concat(SERVER_CTX, cNonce, sNonce), b64d(d.sig))) return this.fail({ code: 'bad_server_sig', msg: 'The server could not prove its identity.' })
    const fp = fingerprint(spub)
    this.fpSeen = fp
    const pinned = await this.o.pins.get(this.o.hostPort)
    const expected = this.o.expectedFp ?? pinned
    if (pinned && pinned !== fp && this.acceptedFp !== fp) {
      this.mismatch = { pinned, got: fp }
      this.set('fp_mismatch')
      this.ws?.close(1000)
      return
    }
    if (expected && expected !== fp) {
      this.mismatch = { pinned: expected, got: fp }
      this.set('fp_mismatch')
      this.ws?.close(1000)
      return
    }
    if (!expected) return this.fail({ code: 'no_fingerprint', msg: 'No fingerprint to check this server against.' })
    this.serverName = d.name
    let join: any
    if (this.join) {
      this.set('joining')
      join = { ...this.join }
      const n = await this.o.solvePow(b64d(d.pow_challenge), this.o.keys.pub, d.pow_bits, (p) => this.set('joining', { powProgress: p }))
      join.pow_nonce = b64e(n)
    }
    const sig = sign(this.o.keys, concat(CLIENT_CTX, sNonce, cNonce, spub))
    this.raw('auth', { account_pub: b64e(this.o.keys.pub), sig: b64e(sig), ...(join ? { join } : {}), ...(this.o.courier ? { courier: true } : {}) })
  }

  private fail(e: ProtoError) {
    this.error = e
    this.set('error')
    this.ws?.close(1000)
  }

  private raw(t: string, d: any, id?: number) {
    this.note('out ' + t)
    this.ws?.send(JSON.stringify(id ? { t, id, d } : { t, d }))
  }

  private note(s: string) {
    this.recent.push(s)
    if (this.recent.length > 200) this.recent.shift()
  }

  private emit(t: string, d: any) { this.handlers.get(t)?.forEach((f) => f(d)) }

  /** Send a request. When the server's per-connection limit refuses it (the request was not
   *  processed), wait the time it asks for and try again, up to 4 times. */
  async request<T = any>(t: string, d: any = {}): Promise<T> {
    for (let attempt = 0; ; attempt++) {
      try { return await this.once<T>(t, d) } catch (e: any) {
        if (e?.code !== 'rate_limited' || e?.msg !== 'too many requests' || attempt >= 4) throw e
        this.limited++
        await new Promise((r) => setTimeout(r, Math.min(5000, (e.retry_ms ?? 200) + 50 + Math.random() * 150)))
      }
    }
  }
  /** Debug: how often requests had to wait for the server's limit. */
  limited = 0

  private once<T>(t: string, d: any): Promise<T> {
    if (this.state !== 'ready') return Promise.reject({ code: 'not_connected', msg: 'Not connected to this server.' })
    const id = this.nextId++
    return new Promise((res, rej) => {
      this.pending.set(id, { res, rej })
      this.raw(t, d, id)
    })
  }

  /** Debug: make the next connect see a different pinned key. */
  async simulateKeyChange() {
    await this.o.pins.set(this.o.hostPort, 'F'.repeat(32))
    this.o.expectedFp = undefined
    this.ws?.close(1000)
  }

  /** Accept a fresh invite's fingerprint after a key change. */
  async acceptNewFingerprint(fp: string) {
    await this.o.pins.set(this.o.hostPort, fp)
    this.o.expectedFp = fp
    this.acceptedFp = fp
    this.mismatch = null
    this.connect(this.join)
  }
}
