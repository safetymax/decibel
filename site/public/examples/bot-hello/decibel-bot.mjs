// decibel-bot.mjs: a small library for Decibel bots in JavaScript (Node 20+, needs the `ws` package).
// Docs: https://decibelchat.de/developers/bots/   License: MIT
//
//   import { Bot } from './decibel-bot.mjs'
//   const bot = new Bot({ invite: process.env.DECIBEL_INVITE, name: 'My Bot' })
//   bot.on('message', async (m) => { if (m.body === '!ping') await m.reply('pong') })
//   bot.start()
//
// It keeps the bot's key in a file, joins with the invite the first time, checks the server against the
// invite's fingerprint on every connect, signs the bot's profile ("bot": true), and reconnects.
import WebSocket from 'ws'
import crypto from 'node:crypto'
import fs from 'node:fs'
import { EventEmitter } from 'node:events'

const b64 = (buf) => Buffer.from(buf).toString('base64url')
const unb64 = (s) => Buffer.from(s, 'base64url')
const ED25519_SPKI = Buffer.from('302a300506032b6570032100', 'hex')

function base32(buf) {
  const A = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = 0, value = 0, out = ''
  for (const byte of buf) {
    value = (value << 8) | byte; bits += 8
    while (bits >= 5) { out += A[(value >>> (bits - 5)) & 31]; bits -= 5 }
  }
  if (bits > 0) out += A[(value << (5 - bits)) & 31]
  return out
}

/** Reads a decibel:// invite link: { host, fingerprint, code }. */
export function parseInvite(link) {
  const u = new URL(String(link ?? '').trim().replace(/^decibel:\/\//, 'https://'))
  const fingerprint = (u.searchParams.get('fp') ?? '').toUpperCase()
  if (fingerprint.length !== 32) throw new Error('not a Decibel invite link (decibel://host:port/?fp=...&i=...)')
  return { host: u.port ? u.host : u.host + ':7700', fingerprint, code: u.searchParams.get('i') ?? '' }
}

/** The fingerprint of a server key: the first 16 bytes of its SHA-256, in hex. */
export const fingerprintOf = (pub) => crypto.createHash('sha256').update(pub).digest().subarray(0, 16).toString('hex').toUpperCase()

/** Account token of a public key: "db1-" + base32. */
export const tokenOf = (pub) => 'db1-' + base32(pub).toLowerCase()

export class DecibelError extends Error {
  constructor(e) { super(e?.msg || e?.code || 'error'); this.code = e?.code; this.retryMs = e?.retry_ms ?? 0 }
}

/**
 * A Decibel bot. Events:
 *   'ready' (welcome)          connected (again); welcome has server, channels, members, roles, voice
 *   'message' (Message)        a new message from someone else (helpers: reply, react, edit-free)
 *   'press' (Press)            someone pressed one of this bot's buttons
 *   'event' (type, data)       every event, for anything else (msg.edited, members.update, voice.update, ...)
 *   'disconnect' (reason)      the connection dropped; the bot reconnects by itself
 */
export class Bot extends EventEmitter {
  /**
   * @param {object} o
   * @param {string} o.invite        decibel:// invite link (needed until the bot has joined once)
   * @param {string} [o.keyFile]     where the bot's key lives (default bot.key; keep it secret)
   * @param {string} [o.name]        display name (default "Bot")
   * @param {string} [o.accent]      color #rrggbb
   * @param {string} [o.status]      short status line, e.g. "Type !help"
   * @param {string} [o.bio]         about text
   * @param {boolean} [o.plain]      ws:// instead of wss:// (only for a local `decibel --dev` server)
   */
  constructor(o) {
    super()
    this.opts = { keyFile: 'bot.key', name: 'Bot', accent: '#9db7d5', ...o }
    this.invite = parseInvite(o.invite)
    this.key = this.#loadKey()
    this.pub = crypto.createPublicKey(this.key).export({ type: 'spki', format: 'der' }).subarray(-32)
    this.token = tokenOf(this.pub)
    this.welcome = null
    this.ws = null
    this.next = 1
    this.waiting = new Map()
    this.backoff = 1000
    this.stopped = false
  }

  #loadKey() {
    const f = this.opts.keyFile
    if (!fs.existsSync(f)) {
      const { privateKey } = crypto.generateKeyPairSync('ed25519')
      fs.writeFileSync(f, privateKey.export({ type: 'pkcs8', format: 'pem' }), { mode: 0o600 })
    }
    return crypto.createPrivateKey(fs.readFileSync(f))
  }

  #sign(...parts) { return crypto.sign(null, Buffer.concat(parts.map((p) => Buffer.from(p))), this.key) }

  #pow(challenge, bits) {
    const nonce = Buffer.alloc(16)
    for (let i = 0n; ; i++) {
      nonce.writeBigUInt64BE(i, 8)
      const h = crypto.createHash('sha256').update(Buffer.concat([challenge, this.pub, nonce])).digest()
      let z = 0
      for (const byte of h) { if (byte === 0) { z += 8; continue } z += Math.clz32(byte) - 24; break }
      if (z >= bits) return nonce
    }
  }

  /** Connects, and keeps reconnecting until stop(). */
  start() { this.stopped = false; this.#connect(); return this }

  stop() { this.stopped = true; this.ws?.close() }

  #connect() {
    const ws = (this.ws = new WebSocket(`${this.opts.plain ? 'ws' : 'wss'}://${this.invite.host}/ws`, { rejectUnauthorized: false }))
    const nonce = crypto.randomBytes(32)
    let stage = 'hello'
    ws.on('open', () => ws.send(JSON.stringify({ t: 'hello', d: { v: 1, nonce: b64(nonce) } })))
    ws.on('message', (raw) => {
      let f
      try { f = JSON.parse(raw) } catch { return }
      if (stage === 'hello') {
        const h = f.d ?? {}, spub = unb64(h.server_pub ?? '')
        const key = crypto.createPublicKey({ key: Buffer.concat([ED25519_SPKI, spub]), format: 'der', type: 'spki' })
        const ok = crypto.verify(null, Buffer.concat([Buffer.from('decibel-server-auth-v1\0'), nonce, unb64(h.nonce)]), key, unb64(h.sig))
        if (!ok || fingerprintOf(spub) !== this.invite.fingerprint) {
          this.stopped = true
          this.emit('error', new Error('the server does not match the invite\'s fingerprint; not connecting'))
          ws.close()
          return
        }
        const auth = { account_pub: b64(this.pub), sig: b64(this.#sign('decibel-client-auth-v1\0', unb64(h.nonce), nonce, spub)) }
        if (!fs.existsSync(this.opts.keyFile + '.joined')) auth.join = { invite: this.invite.code, accept_rules: true, pow_nonce: b64(this.#pow(unb64(h.pow_challenge), h.pow_bits)) }
        ws.send(JSON.stringify({ t: 'auth', d: auth }))
        stage = 'auth'
        return
      }
      if (stage === 'auth') {
        if (f.t === 'error') {
          this.stopped = f.d?.code !== 'rate_limited'
          this.emit('error', new DecibelError(f.d))
          ws.close()
          return
        }
        fs.writeFileSync(this.opts.keyFile + '.joined', '')
        stage = 'ready'
        this.backoff = 1000
        this.welcome = f.d
        this.setProfile().catch((e) => this.emit('error', e))
        this.emit('ready', f.d)
        return
      }
      if (f.id && this.waiting.has(f.id)) {
        const w = this.waiting.get(f.id)
        this.waiting.delete(f.id)
        clearTimeout(w.timer)
        f.t === 'error' ? w.reject(new DecibelError(f.d)) : w.resolve(f.d)
        return
      }
      this.#dispatch(f.t, f.d)
    })
    ws.on('error', (e) => this.emit('connection-error', e))
    ws.on('close', () => {
      for (const w of this.waiting.values()) { clearTimeout(w.timer); w.reject(new DecibelError({ code: 'disconnected', msg: 'disconnected' })) }
      this.waiting.clear()
      if (this.ws === ws) this.ws = null
      this.emit('disconnect')
      if (this.stopped) return
      setTimeout(() => this.#connect(), this.backoff)
      this.backoff = Math.min(this.backoff * 2, 60000)
    })
  }

  #dispatch(t, d) {
    this.emit('event', t, d)
    if (t === 'msg.new' && d?.message && d.message.author !== this.token && !d.message.webhook) {
      const m = d.message
      m.reply = (body, opts = {}) => this.send(m.channel_id, body, { reply_to: m.id, ...opts })
      m.react = (emoji) => this.request('react.toggle', { message_id: m.id, emoji })
      this.emit('message', m)
    }
    if (t === 'msg.pressed') {
      const p = { ...d, reply: (body, opts = {}) => this.send(d.channel_id, body, opts) }
      this.emit('press', p)
    }
  }

  /** One call; resolves with its answer, rejects with a DecibelError ({ code, retryMs }). */
  request(t, d = {}, timeoutMs = 30000) {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return Promise.reject(new DecibelError({ code: 'disconnected', msg: 'not connected' }))
    const id = this.next++
    this.ws.send(JSON.stringify({ t, id, d }))
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => { this.waiting.delete(id); reject(new DecibelError({ code: 'timeout', msg: t + ' got no answer' })) }, timeoutMs)
      this.waiting.set(id, { resolve, reject, timer })
    })
  }

  /** Sends a message. opts: reply_to, thread_id, buttons [{ id, label, style?, icon? }]. Returns the message. */
  async send(channelId, body, opts = {}) {
    return (await this.request('msg.send', { channel_id: channelId, body, ...opts })).message
  }

  /** Changes the bot's own message (buttons: [] removes them; leave out to keep). */
  async edit(messageId, body, opts = {}) {
    return (await this.request('msg.edit', { id: messageId, body, ...opts })).message
  }

  /** Signs and publishes the profile (name, accent, status, bio; always "bot": true). */
  async setProfile(changes = {}) {
    Object.assign(this.opts, changes)
    const { name, accent, status, bio } = this.opts
    const doc = JSON.stringify({ v: 1, server_fp: this.invite.fingerprint, name, accent, ...(status ? { status } : {}), ...(bio ? { bio } : {}), bot: true, updated_at: Date.now() })
    return this.request('profile.set', { doc, sig: b64(this.#sign('decibel-profile-v1\0', doc)) })
  }

  /** Channels from the latest welcome. */
  get channels() { return this.welcome?.channels ?? [] }
}
