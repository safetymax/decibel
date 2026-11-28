// A complete Decibel bot in one file: joins a server with an invite link, answers "!hello" with a
// message that has a button, and says who pressed it. Walkthrough: https://decibelchat.de/developers/bots/
//
//   npm install
//   DECIBEL_INVITE='decibel://host:7700/?fp=...&i=...' node bot.mjs
//
// The bot's key is saved in bot.key; keep it (it IS the bot's account) and keep it secret.
import WebSocket from 'ws'
import crypto from 'node:crypto'
import fs from 'node:fs'

// ---- 1. The bot's account: an Ed25519 key pair -------------------------------------------------------
const KEY_FILE = process.env.DECIBEL_KEY_FILE ?? 'bot.key'
if (!fs.existsSync(KEY_FILE)) {
  const { privateKey } = crypto.generateKeyPairSync('ed25519')
  fs.writeFileSync(KEY_FILE, privateKey.export({ type: 'pkcs8', format: 'pem' }), { mode: 0o600 })
}
const privateKey = crypto.createPrivateKey(fs.readFileSync(KEY_FILE))
const publicRaw = crypto.createPublicKey(privateKey).export({ type: 'spki', format: 'der' }).subarray(-32)
const sign = (bytes) => crypto.sign(null, bytes, privateKey)

// Bytes travel as unpadded base64url; account tokens are "db1-" + base32 of the public key.
const b64 = (buf) => Buffer.from(buf).toString('base64url')
const unb64 = (s) => Buffer.from(s, 'base64url')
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
const myToken = 'db1-' + base32(publicRaw).toLowerCase()

// ---- 2. The invite: where the server is, and its fingerprint (pinned: we only talk to that server) ----
const invite = new URL((process.env.DECIBEL_INVITE ?? '').replace('decibel://', 'https://'))
const host = invite.port ? invite.host : invite.host + ':7700'
const pinnedFP = (invite.searchParams.get('fp') ?? '').toUpperCase()
const inviteCode = invite.searchParams.get('i')
if (pinnedFP.length !== 32) { console.error('Set DECIBEL_INVITE to an invite link (decibel://...)'); process.exit(1) }
const fingerprint = (pub) => crypto.createHash('sha256').update(pub).digest().subarray(0, 16).toString('hex').toUpperCase()

// Joining asks for a little proof of work (spam protection): find a nonce so that
// sha256(challenge || public key || nonce) starts with `bits` zero bits.
function proofOfWork(challenge, bits) {
  const nonce = Buffer.alloc(16)
  for (let i = 0n; ; i++) {
    nonce.writeBigUInt64BE(i, 8)
    const h = crypto.createHash('sha256').update(Buffer.concat([challenge, publicRaw, nonce])).digest()
    let zeros = 0
    for (const byte of h) { if (byte === 0) { zeros += 8; continue } zeros += Math.clz32(byte) - 24; break }
    if (zeros >= bits) return nonce
  }
}

// ---- 3. Connect: hello -> server_hello (check the server) -> auth (prove who we are) -> welcome ----
let ws, nextId = 1
const waiting = new Map()
function request(t, d) { // one call; resolves with its answer or rejects with { code, msg }
  const id = nextId++
  ws.send(JSON.stringify({ t, id, d }))
  return new Promise((resolve, reject) => waiting.set(id, { resolve, reject }))
}

function connect() {
  // Most servers use a self-signed certificate; that's fine because we check the server's key below.
  // DECIBEL_PLAIN=1 is for a local test server started with `decibel --dev` (plain ws:// on 127.0.0.1).
  ws = new WebSocket(`${process.env.DECIBEL_PLAIN ? 'ws' : 'wss'}://${host}/ws`, { rejectUnauthorized: false })
  const clientNonce = crypto.randomBytes(32)
  let stage = 'hello'
  ws.on('open', () => ws.send(JSON.stringify({ t: 'hello', d: { v: 1, nonce: b64(clientNonce) } })))
  ws.on('message', async (raw) => {
    const f = JSON.parse(raw)
    if (stage === 'hello') { // the server proves it holds the key behind the pinned fingerprint
      const h = f.d, serverPub = unb64(h.server_pub)
      const signed = Buffer.concat([Buffer.from('decibel-server-auth-v1\0'), clientNonce, unb64(h.nonce)])
      const spki = Buffer.concat([Buffer.from('302a300506032b6570032100', 'hex'), serverPub])
      const ok = crypto.verify(null, signed, crypto.createPublicKey({ key: spki, format: 'der', type: 'spki' }), unb64(h.sig))
      if (!ok || fingerprint(serverPub) !== pinnedFP) { console.error('This is not the server from the invite. Stopping.'); process.exit(1) }
      const auth = { account_pub: b64(publicRaw), sig: b64(sign(Buffer.concat([Buffer.from('decibel-client-auth-v1\0'), unb64(h.nonce), clientNonce, serverPub]))) }
      if (!fs.existsSync(KEY_FILE + '.joined')) auth.join = { invite: inviteCode, accept_rules: true, pow_nonce: b64(proofOfWork(unb64(h.pow_challenge), h.pow_bits)) }
      ws.send(JSON.stringify({ t: 'auth', d: auth }))
      stage = 'auth'
      return
    }
    if (stage === 'auth') {
      if (f.t === 'error') { console.error('Login refused:', f.d); process.exit(1) }
      fs.writeFileSync(KEY_FILE + '.joined', '') // joined once: later logins need no invite
      stage = 'ready'
      onWelcome(f.d)
      return
    }
    if (f.id && waiting.has(f.id)) { // the answer to one of our requests
      const w = waiting.get(f.id); waiting.delete(f.id)
      f.t === 'error' ? w.reject(f.d) : w.resolve(f.d)
      return
    }
    onEvent(f.t, f.d).catch((e) => console.error(f.t, e))
  })
  ws.on('close', () => { stage = 'closed'; console.log('Disconnected; reconnecting in 5 s'); setTimeout(connect, 5000) })
  ws.on('error', (e) => console.error('connection:', e.message))
}

// ---- 4. Who we are on this server: a signed profile with "bot": true (people see a Bot tag) ----------
async function onWelcome(welcome) {
  console.log(`Connected to "${welcome.server?.name}" as ${myToken}`)
  const doc = JSON.stringify({ v: 1, server_fp: pinnedFP, name: 'Hello Bot', accent: '#9db7d5', status: 'Type !hello', bot: true, updated_at: Date.now() })
  await request('profile.set', { doc, sig: b64(sign(Buffer.concat([Buffer.from('decibel-profile-v1\0'), Buffer.from(doc)]))) })
}

// ---- 5. What the bot does: events in, calls out ------------------------------------------------------
async function onEvent(t, d) {
  if (t === 'msg.new') {
    const m = d.message
    if (m.author === myToken || m.body.trim() !== '!hello') return
    await request('msg.send', {
      channel_id: m.channel_id,
      reply_to: m.id,
      body: 'Hello! I am a bot. Press the button.',
      buttons: [{ id: 'wave', label: 'Wave back', style: 'primary' }],
    })
  }
  if (t === 'msg.pressed' && d.button === 'wave') { // only this bot hears about presses on its buttons
    await request('react.toggle', { message_id: d.message_id, emoji: '👋' })
    await request('msg.send', { channel_id: d.channel_id, body: `<@${d.by}> waved back.` })
  }
}

connect()
