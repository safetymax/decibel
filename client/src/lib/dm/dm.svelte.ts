// Friends and end-to-end encrypted DMs (spec docs/superpowers/specs/2026-11-24-decibel-friends-dms-design.md, M3a).
// Multi-device (spec 2026-11-25-multi-device-design.md): the account's signed card lists its devices;
// every message carries one Olm ciphertext per recipient device. State lives in IndexedDB on this
// device; Olm state is pickled with a key derived from the account seed (unreadable without the vault).
import { sha256 } from '@noble/hashes/sha2.js'
import { utf8ToBytes } from '@noble/hashes/utils.js'
import { accountToken, parseAccountToken } from '../crypto/ident'
import { keyPairFromSeed, type KeyPair } from '../crypto/keys'
import { b64d, b64e } from '../net/b64'
import { Connection } from '../net/conn'
import type { Pins } from '../net/pins'
import { desktopWsFactory } from '../net/desktop'
import { isTauri } from '../vault/tauri-store'
import type { KV } from '../idb'
import type { ServerState } from '../state/server.svelte'
import { canonical, cardDevices, cardOk, makeCard, makePayload, mergeDevices, newerCard, payloadOk, type CardDevice, type DmCard, type GroupMember, type Payload, type Route } from './card'
import { loadOlm, type Olm } from './olm'
import { safetyNumber } from './safety'
import { cleanRefs, inlineImage, MAX_FILES, openFile, sealFile, type AttachRef } from './attach'
import { desktopPost } from '../net/desktop'

/** 'peer': someone you share a group DM with who isn't your friend (never listed under Friends). */
export type FriendState = 'friend' | 'outgoing' | 'incoming' | 'peer' | 'self'

/** A group DM (spec 2026-11-25-group-dms-design.md): up to 10 people, pairwise-encrypted fan-out. */
export interface Group {
  id: string
  name: string
  owner: string
  version: number
  members: GroupMember[]
  /** Group mailboxes I opened for this group (their tokens are in my members entry). */
  myBoxes: Route[]
  unread: number
  lastAt: number
}
export const MAX_GROUP = 10
export const convOf = (groupId: string) => 'g:' + groupId

export interface Friend {
  account: string
  name: string
  state: FriendState
  card: DmCard
  /** Where I deliver to them (their mailboxes, with the tokens they gave me). */
  theirRoutes: Route[]
  /** Mailboxes I opened for them on my servers. */
  myBoxes: Route[]
  since: number
  /** Where the request came from (server name), for the requests list. */
  via?: string
  /** Old single-device session (migrated into `sessions` on start). */
  session?: string
  /** Olm session per device of theirs (device id -> pickle). */
  sessions?: Record<string, string>
  unread: number
  lastAt: number
  /** Ids of their messages they deleted (a delete can arrive before the message). */
  deleted?: string[]
  /** Their device key when I verified the safety number (a new key = not verified any more). */
  verifiedKey?: string
  /** What they shared of their profile in the DM (signed, encrypted; the picture is an attachment). */
  profile?: FriendProfile
  /** Fingerprint of the profile I last sent them (resend when mine changes). */
  profileSent?: string
}

export interface FriendProfile { name: string; pronouns?: string; accent?: string; avatar?: DmAttachment; at: number }
/** My side: what friends see of me in DMs (from the main profile). */
export interface MyDmProfile { name: string; pronouns?: string; accent?: string; avatar?: { mime: string; bytes: Uint8Array } }

/** Reactions are short (one emoji, maybe with modifiers); anything else is dropped. */
export function reactionOk(e: unknown): e is string {
  return typeof e === 'string' && e.length > 0 && e.length <= 32 && !/\s/.test(e)
}

/** Add or take back one person's reaction (pure; returns a new map). */
export function toggleReaction(r: Record<string, string[]> | undefined, emoji: string, who: string, on: boolean): Record<string, string[]> {
  const out = { ...(r ?? {}) }
  const cur = (out[emoji] ?? []).filter((x) => x !== who)
  if (on) cur.push(who)
  if (cur.length) out[emoji] = cur
  else delete out[emoji]
  return out
}

export interface DmMessage {
  id: string
  from: string
  text: string
  ts: number
  reply_to?: string
  /** Mine only: queued (not yet in any inbox), sent (in n of m inboxes), failed for good. */
  status?: 'queued' | 'sent' | 'failed'
  delivered?: number
  routes?: number
  /** Attachments: the file bytes live in the KV under dmf:<sha>. */
  att?: DmAttachment[]
  /** When the author last edited it. */
  edited?: number
  /** emoji -> who reacted (account tokens). */
  reactions?: Record<string, string[]>
}

export type DmAttachment = AttachRef & { state: 'pending' | 'ready' | 'failed'; error?: string }
export interface OutFile { name: string; mime: string; bytes: Uint8Array; kind?: 'voice' }

interface MyRoute { host: string; fp: string; requestBox?: string }
interface Outbox { id: string; friend: string; tries: number; done: string[]
  /** Old entries: the finished envelope. New entries: the signed payload, sealed per device at send time. */
  body?: string
  payload?: string
  /** Ciphertext per recipient device, kept so a retry sends the same bytes (the ratchet moved once). */
  parts?: Record<string, { o: number; b: string }>
  /** Group messages: the conversation whose status this entry counts toward ('g:<id>'), counted once. */
  conv?: string; counted?: boolean }

interface Persist {
  v: 1
  device?: string
  deviceId: string
  routes: MyRoute[]
  friends: Record<string, Friend>
  outbox: Outbox[]
  allowRequests: boolean
  /** Request mailboxes behind my friend links. */
  linkBoxes?: (Route & { expires: number })[]
  groups?: Record<string, Group>
  /** My account's card as I last published it (all my devices). */
  myCard?: DmCard
  deviceName?: string
  synced?: boolean
}

/** A readable default name for this device ("Windows app", "Linux app", "Firefox"...). */
function defaultDeviceName() {
  const ua = typeof navigator !== 'undefined' ? navigator.userAgent : ''
  const os = /Windows/.test(ua) ? 'Windows' : /Mac OS/.test(ua) ? 'Mac' : /Android/.test(ua) ? 'Android' : /iPhone|iPad/.test(ua) ? 'iPhone' : /Linux/.test(ua) ? 'Linux' : 'This device'
  return isTauri() ? `${os} app` : `${os} browser`
}

/** Payloads my other devices get a copy of. */
const MIRROR = new Set(['msg', 'edit', 'delete', 'react', 'gmsg', 'gedit', 'gdelete', 'greact'])

const rid = () => b64e(crypto.getRandomValues(new Uint8Array(12)))

/** Envelope as stored in a mailbox. v1: one Olm message. v2: one per recipient device (`p`).
 *  `c` (sender device key) only on requests. */
type Part = { o: number; b: string }
type Outer = { v: 1; o: number; b: string; c?: string } | { v: 2; p: Record<string, Part>; c?: string }

export class DmService {
  friends = $state<Record<string, Friend>>({})
  groups = $state<Record<string, Group>>({})
  messages = $state<Record<string, DmMessage[]>>({})
  routes = $state<MyRoute[]>([])
  allowRequests = $state(true)
  /** Last inbox setup error per server (shown in "Where friends can reach you"). */
  setupErr = $state<Record<string, string>>({})
  linkBoxes = $state<(Route & { expires: number })[]>([])
  ready = $state(false)
  error = $state('')
  /** Debug log. */
  log = $state<string[]>([])

  private olm!: Olm
  private device: any
  private deviceId = ''
  /** My card as published (all my devices); null until the first inbox setup. */
  myCard = $state<DmCard | null>(null)
  deviceName = ''
  /** This device was removed from the account on another device: DMs stop here. */
  removed = $state(false)
  /** Got friends/groups from a sibling device (or has always been the only device). */
  synced = $state(false)
  private mirrored = new Set<string>()
  private pickleKey = new Uint8Array(32)
  private keys!: KeyPair
  private me = ''
  private outbox: Outbox[] = []
  private servers: ServerState[] = []
  private couriers = new Map<string, { c: Connection; idle: ReturnType<typeof setTimeout> | null }>()
  private unsubs: (() => void)[] = []
  private timer: ReturnType<typeof setInterval> | null = null
  private deviceTimer: ReturnType<typeof setInterval> | null = null
  private busy: Promise<unknown> = Promise.resolve()

  constructor(private kv: KV, private accountId: string, seed: Uint8Array, private pins: Pins) {
    this.keys = keyPairFromSeed(seed)
    this.me = accountToken(this.keys.pub)
    this.pickleKey = sha256(new Uint8Array([...utf8ToBytes('decibel-dm-pickle-v1'), ...seed]))
  }

  get token() { return this.me }
  private note(s: string) { this.log = [...this.log.slice(-80), `${new Date().toLocaleTimeString()} ${s}`] }
  private key() { return `dm:${this.accountId}` }
  private msgKey(f: string) { return `dm:${this.accountId}:m:${f}` }

  /** Serialise everything that touches Olm state or the stored record. */
  private serial<T>(fn: () => Promise<T>): Promise<T> {
    const p = this.busy.then(fn, fn)
    this.busy = p.catch(() => {})
    return p
  }

  async start(servers: ServerState[], olmBytes?: BufferSource) {
    this.olm = await loadOlm(olmBytes)
    const p = (await this.kv.get<Persist>(this.key())) ?? { v: 1, deviceId: rid(), routes: [], friends: {}, outbox: [], allowRequests: true }
    this.device = p.device ? this.olm.Device.restore(p.device, this.pickleKey) : new this.olm.Device()
    this.deviceId = p.deviceId
    this.myCard = p.myCard ?? null
    this.deviceName = p.deviceName ?? defaultDeviceName()
    this.routes = p.routes
    // Single-device sessions become the session with that friend's (only) device.
    for (const f of Object.values(p.friends)) {
      if (f.session && !f.sessions) { const d = cardDevices(f.card)[0]; if (d) f.sessions = { [d.id]: f.session } }
      delete f.session
    }
    this.friends = p.friends
    this.outbox = p.outbox
    this.allowRequests = p.allowRequests
    this.linkBoxes = (p.linkBoxes ?? []).filter((b) => b.expires > Date.now())
    this.groups = p.groups ?? {}
    this.synced = p.synced ?? Object.values(p.friends).some((f) => f.state !== 'self')
    for (const f of Object.keys(this.friends)) this.messages[f] = (await this.kv.get<DmMessage[]>(this.msgKey(f))) ?? []
    for (const g of Object.keys(this.groups)) this.messages[convOf(g)] = (await this.kv.get<DmMessage[]>(this.msgKey(convOf(g)))) ?? []
    await this.save()
    this.attach(servers)
    this.ready = true
    this.timer = setInterval(() => this.flush(), 20_000)
    this.deviceTimer = setInterval(() => this.refreshDevices().catch(() => {}), 5 * 60_000)
    setTimeout(() => this.shareProfiles(), 3000)
  }

  stop() {
    this.unsubs.forEach((f) => f())
    this.unsubs = []
    if (this.timer) clearInterval(this.timer)
    if (this.deviceTimer) clearInterval(this.deviceTimer)
    for (const { c } of this.couriers.values()) c.close()
    this.couriers.clear()
  }

  private async save() {
    const p: Persist = { v: 1, device: this.device.pickle(this.pickleKey), deviceId: this.deviceId, routes: $state.snapshot(this.routes),
      friends: $state.snapshot(this.friends) as Record<string, Friend>, outbox: this.outbox, allowRequests: this.allowRequests,
      linkBoxes: $state.snapshot(this.linkBoxes), groups: $state.snapshot(this.groups) as Record<string, Group>,
      myCard: $state.snapshot(this.myCard) as DmCard | undefined, deviceName: this.deviceName, synced: this.synced }
    await this.kv.set(this.key(), p)
  }

  private async saveMsgs(f: string) { await this.kv.set(this.msgKey(f), $state.snapshot(this.messages[f] ?? [])) }

  /** Watch the account's servers: set up routes, fetch and receive mail. */
  attach(servers: ServerState[]) {
    this.unsubs.forEach((f) => f())
    this.unsubs = []
    this.servers = servers
    for (const s of servers) {
      this.unsubs.push(s.conn.on('welcome', () => this.trySetup(s)))
      this.unsubs.push(s.conn.on('mailbox.new', ({ envelope }) => this.serial(() => this.receive(s, [envelope])).catch((e) => this.note('receive: ' + e))))
      if (s.status === 'ready') this.trySetup(s)
    }
  }

  /** Set up one server as an inbox; remembers the error so the reachability list can explain itself. */
  trySetup(s: ServerState) {
    return this.serial(() => this.setupServer(s)).then(() => {
      if (this.setupErr[s.hostPort]) { const { [s.hostPort]: _, ...rest } = this.setupErr; this.setupErr = rest }
    }).catch((e) => {
      const msg = String(e?.msg ?? e?.message ?? e)
      this.setupErr = { ...this.setupErr, [s.hostPort]: msg }
      this.note('setup ' + s.hostPort + ': ' + msg)
    })
  }

  /** "Try again" in the reachability list. */
  retrySetup() { return Promise.all(this.servers.map((s) => this.trySetup(s))) }

  /** Per server: can friends reach me there, and if not, why (shown on the Friends page). */
  reachability() {
    return this.servers.map((s) => {
      const name = s.server?.name || s.hostPort
      const route = this.routes.find((r) => r.host === s.hostPort)
      let state: 'inbox' | 'persona' | 'off' | 'offline' | 'full' | 'setup'
      let why: string
      const err = this.setupErr[s.hostPort]
      if (route) {
        state = 'inbox'
        why = route.requestBox ? 'Friends can reach you here and members can send you requests.'
          : !this.allowRequests ? 'Friends can reach you here. Friend requests are turned off (Privacy).'
          : 'Friends can reach you here, but friend requests are not set up yet' + (err ? ': ' + err : ' (it retries when you reconnect).')
        if (!route.requestBox && this.allowRequests && err) state = 'setup'
      }
      else if (s.status !== 'ready') { state = 'offline'; why = 'Not connected right now.' }
      else if (s.token !== this.me) { state = 'persona'; why = 'Switching this server to your main identity…' }
      else if (!s.dmMailboxes) { state = 'off'; why = "This server doesn't keep DM mailboxes (the host turned them off)." }
      else if (this.routes.length >= 3) { state = 'full'; why = 'You already use 3 servers as inboxes (' + this.routes.map((r) => r.host).join(', ') + ').' }
      else { state = 'setup'; why = err ? 'Setup failed: ' + err + '.' : 'Setting up…' }
      return { host: s.hostPort, name, state, why, err: !!err }
    })
  }

  /** Servers usable as my inbox routes: main identity (personas stay unlinkable) and mailboxes on. */
  private eligible(s: ServerState) { return s.token === this.me && s.dmMailboxes && s.status === 'ready' }

  private async setupServer(s: ServerState) {
    if (!this.eligible(s)) return
    this.pruneRoutes(s)
    let r = this.routes.find((x) => x.host === s.hostPort)
    let added = false
    if (!r && this.routes.length < 3) {
      this.routes = [...this.routes, { host: s.hostPort, fp: s.fp }]
      r = this.routes.find((x) => x.host === s.hostPort)! // the reactive copy: writes below must go through it
      this.note('new inbox route ' + s.hostPort)
      added = true
    }
    if (r) {
      // Merge myself into the account's newest device list and publish it here.
      const got = await s.conn.request<{ card: DmCard | null }>('dm.card.get').catch(() => ({ card: null }))
      const base = newerCard(cardOk(got.card, this.me) ? got.card : null, this.myCard)
      if (base?.v === 2 && base.revoked?.includes(this.deviceId)) {
        this.removed = true
        this.myCard = base
        this.note('this device was removed from the account')
        await this.save()
        return
      }
      const before = cardDevices(this.myCard).map((d) => d.id).sort().join(',')
      // The account's first device (no other device in the list) is the source of truth.
      if (!cardDevices(base).some((d) => d.id !== this.deviceId)) this.synced = true
      const m = mergeDevices(base, this.myDevice())
      this.myCard = makeCard(this.keys, m.devices, m.revoked)
      await s.conn.request('dm.card.set', { card: this.myCard })
      if (before !== m.devices.map((d) => d.id).sort().join(',')) this.onDevicesChanged()
      this.note('setup ' + s.hostPort + ': card published')
      // Keep 20 one-time keys up there, plus a fallback key.
      const left = (await s.conn.request<{ left: number }>('mailbox.keys.put', { keys: [], device: this.deviceId }).catch(() => ({ left: 0 }))).left
      if (left < 10) {
        const otks: { id: string; key: string }[] = JSON.parse(this.device.new_one_time_keys(20 - left))
        const fb = JSON.parse(this.device.new_fallback_key())
        const keys = otks.map((k) => ({ device: this.deviceId, key_id: k.id, key: b64e(utf8ToBytes(k.key)) }))
        if (fb) keys.push({ device: this.deviceId, key_id: 'fb-' + fb.id, key: b64e(utf8ToBytes(fb.key)), fallback: true } as any)
        await s.conn.request('mailbox.keys.put', { keys })
        this.device.mark_published()
      }
      this.note('setup ' + s.hostPort + ': keys ok')
      if (this.allowRequests && !r.requestBox) {
        const tok = crypto.getRandomValues(new Uint8Array(32)) // nobody needs it: requests come through the server
        r.requestBox = (await s.conn.request<{ id: string }>('mailbox.open', { kind: 'request', token_hash: b64e(sha256(tok)) })).id
      }
      if (added) await this.announceRoute(s)
      await this.save()
    }
    await this.fetchAll(s)
    this.flush()
    this.retryAttachments()
  }

  /** Free route slots: drop routes on servers this account left, and when all 3 slots are
   *  taken let a reachable server replace a loopback one (friends elsewhere can't reach 127.0.0.1). */
  private pruneRoutes(s: ServerState) {
    const known = new Set(this.servers.map((x) => x.hostPort))
    let drop = this.routes.filter((r) => !known.has(r.host))
    const full = this.routes.length - drop.length >= 3
    if (full && !isLoopback(s.hostPort) && !this.routes.some((r) => r.host === s.hostPort)) {
      const lo = this.routes.find((r) => isLoopback(r.host) && !drop.includes(r))
      if (lo) drop = [...drop, lo]
    }
    if (!drop.length) return
    const gone = new Set(drop.map((r) => r.host))
    this.routes = this.routes.filter((r) => !gone.has(r.host))
    this.note('dropped inbox routes ' + [...gone].join(', '))
    for (const f of Object.values(this.friends)) {
      const before = f.myBoxes.length
      f.myBoxes = f.myBoxes.filter((b) => !gone.has(b.host))
      if (f.state === 'friend' && f.myBoxes.length !== before)
        this.queue(f, makePayload(this.keys, { k: 'routes', id: rid(), ts: Date.now(), routes: f.myBoxes }))
    }
  }

  private async fetchAll(s: ServerState) {
    for (let after = 0, i = 0; i < 20; i++) {
      const r = await s.conn.request<{ envelopes: any[]; more: boolean }>('mailbox.fetch', { after_id: after, device: this.deviceId })
      if (r.envelopes.length) await this.receive(s, r.envelopes)
      if (!r.more || !r.envelopes.length) break
      after = r.envelopes[r.envelopes.length - 1].id
    }
  }

  private friendByBox(host: string, mailbox: string) {
    return Object.values(this.friends).find((f) => f.myBoxes.some((b) => b.host === host && b.mailbox === mailbox))
  }

  private groupByBox(host: string, mailbox: string) {
    return Object.values(this.groups).find((g) => g.myBoxes.some((b) => b.host === host && b.mailbox === mailbox))
  }

  private trialDecrypt(g: Group, outer: Outer): { f: Friend; p: Payload } | null {
    for (const m of g.members) {
      const f = this.friends[m.account]
      if (!f || m.account === this.me) continue
      try {
        const p = this.openFrom(f, outer)
        if (p.from === f.account) return { f, p }
      } catch { /* not this member */ }
    }
    return null
  }

  /** My part of an envelope (v1: the whole message). */
  private myPart(outer: Outer): Part | null {
    if (outer.v === 2) return outer.p?.[this.deviceId] ?? null
    return { o: outer.o, b: outer.b }
  }

  /** Decrypt an envelope from friend f: try each of their devices (the sender device isn't on the
   *  envelope). A wrong device fails without changing state; the right one's session is saved. */
  private openFrom(f: Friend, outer: Outer): Payload {
    const part = this.myPart(outer)
    if (!part) throw new Error('no part for this device (the sender does not know it yet)')
    let lastErr: unknown = null
    for (const d of cardDevices(f.card)) {
      try {
        let sess = this.sess(f, d.id)
        let plain: string
        if (part.o === 0 && (!sess || !sess.matches(d.curve, part.b))) {
          const ib = this.device.inbound(d.curve, part.b)
          plain = ib.plaintext
          sess = ib.session()
        } else {
          if (!sess) continue
          plain = sess.decrypt(part.o, part.b)
        }
        const p = JSON.parse(plain) as Payload
        this.setSess(f, d.id, sess!)
        return p
      } catch (e) { lastErr = e }
    }
    throw lastErr ?? new Error('no session with any of their devices')
  }

  private sess(f: Friend, device: string) {
    const pk = f.sessions?.[device]
    return pk ? this.olm.OlmSession.restore(pk, this.pickleKey) : null
  }
  private setSess(f: Friend, device: string, sess: any) {
    f.sessions = { ...(f.sessions ?? {}), [device]: sess.pickle(this.pickleKey) }
  }
  private hasSession(f: Friend) { return Object.keys(f.sessions ?? {}).length > 0 }

  private myDevice(): CardDevice { return { id: this.deviceId, curve: this.device.curve25519(), ed: this.device.ed25519(), name: this.deviceName } }
  /** My current card (before the first setup: one with just this device). */
  private cardNow(): DmCard { return this.myCard ?? makeCard(this.keys, [this.myDevice()]) }
  /** The record for my own account (my other devices), created on demand. */
  private self(): Friend {
    let f = this.friends[this.me]
    if (!f) {
      f = { account: this.me, name: 'My devices', state: 'self', card: this.cardNow(), theirRoutes: [], myBoxes: [], since: Date.now(), unread: 0, lastAt: 0 }
      this.friends[this.me] = f
    }
    if (this.myCard) f.card = newerCard(f.card, this.myCard)!
    return f
  }
  private otherDevices() { return cardDevices(this.myCard).filter((d) => d.id !== this.deviceId) }

  /** My account's device list changed: tell friends (they encrypt for new devices too) and give my
   *  other devices what they need (self mailboxes, friends, groups). */
  private onDevicesChanged() {
    this.note('my devices: ' + cardDevices(this.myCard).map((d) => d.name || d.id).join(', '))
    const card = this.myCard
    if (!card) return
    for (const f of Object.values(this.friends)) if (f.state === 'friend') this.queue(f, makePayload(this.keys, { k: 'devices', id: rid(), ts: Date.now(), card }))
    if (this.otherDevices().length) setTimeout(() => this.serial(() => this.sendSync()).catch((e) => this.note('sync: ' + e)), 0)
    this.flush()
  }

  /** Read my account's card again (another device may have joined) and react to changes. */
  refreshDevices() {
    return this.serial(async () => {
      const s = this.servers.find((x) => this.eligible(x))
      if (!s) return
      const got = await s.conn.request<{ card: DmCard | null }>('dm.card.get').catch(() => ({ card: null }))
      if (!cardOk(got.card, this.me)) return
      const before = cardDevices(this.myCard).map((d) => d.id).sort().join(',')
      const merged = newerCard(this.myCard, got.card)
      if (merged?.v === 2 && merged.revoked?.includes(this.deviceId)) { this.removed = true; this.myCard = merged; await this.save(); return }
      this.myCard = merged
      if (cardDevices(merged).map((d) => d.id).sort().join(',') !== before) this.onDevicesChanged()
      await this.save()
    })
  }

  /** Settings > Devices: rename this device (republished in my card). */
  renameDevice(name: string) {
    this.deviceName = name.trim().slice(0, 40) || defaultDeviceName()
    return this.serial(() => this.save()).then(() => this.retrySetup())
  }

  /** Settings > Devices: remove another device of mine. It stops getting messages; if it was lost,
   *  its keys can't read anything new. */
  removeDevice(id: string) {
    return this.serial(async () => {
      if (id === this.deviceId || !this.myCard) return
      const devices = cardDevices(this.myCard).filter((d) => d.id !== id)
      const revoked = [...(this.myCard.v === 2 ? this.myCard.revoked ?? [] : []), id]
      this.myCard = makeCard(this.keys, devices, revoked)
      for (const s of this.servers.filter((x) => this.eligible(x))) {
        await s.conn.request('dm.card.set', { card: this.myCard }).catch((e) => this.note('remove device on ' + s.hostPort + ': ' + (e?.msg ?? e)))
        await s.conn.request('mailbox.device.forget', { device: id }).catch(() => {})
      }
      const me = this.friends[this.me]
      if (me?.sessions) { const { [id]: _, ...rest } = me.sessions; me.sessions = rest; me.card = this.myCard }
      this.onDevicesChanged()
      await this.save()
    })
  }

  /** My devices for Settings (this one first). */
  devices() {
    return cardDevices(this.myCard).map((d) => ({ ...d, me: d.id === this.deviceId })).sort((a, b) => Number(b.me) - Number(a.me) || (b.at ?? 0) - (a.at ?? 0))
  }

  /** Send my friends, groups and self mailboxes to my other devices (inside serial()). */
  private async sendSync() {
    if (!this.otherDevices().length || !this.synced) return // a fresh device has nothing to give yet
    const me = this.self()
    if (!me.myBoxes.length) {
      me.myBoxes = await this.openBoxes('self')
      me.theirRoutes = me.myBoxes
    }
    if (!me.theirRoutes.length) return
    const strip = (f: Friend) => ({ account: f.account, name: f.name, state: f.state, card: f.card, theirRoutes: f.theirRoutes, myBoxes: f.myBoxes, since: f.since, profile: f.profile ? { ...f.profile, avatar: undefined } : undefined })
    const snapshot = {
      self: me.myBoxes,
      friends: Object.values(this.friends).filter((f) => f.state === 'friend' || f.state === 'peer').map(strip),
      groups: Object.values(this.groups).map((g) => ({ ...$state.snapshot(g), unread: 0 })),
    }
    this.queue(me, makePayload(this.keys, { k: 'sync', id: rid(), ts: Date.now(), snapshot }))
    await this.save()
    this.flush()
  }

  /** A sync from my other device: take over friends, groups and self routes I don't have yet. */
  private async applySync(p: Payload) {
    const snap = p.snapshot as { self?: Route[]; friends?: Friend[]; groups?: Group[] } | undefined
    if (!snap) return
    const me = this.self()
    if (snap.self?.length) { me.myBoxes = snap.self.slice(0, 3); me.theirRoutes = me.myBoxes }
    let added = 0
    for (const r of snap.friends ?? []) {
      if (!r?.account || r.account === this.me || !cardOk(r.card, r.account)) continue
      const have = this.friends[r.account]
      if (have && have.state === 'friend') { have.card = newerCard(have.card, r.card)!; continue }
      this.friends[r.account] = { account: r.account, name: String(r.name ?? '').slice(0, 64), state: r.state === 'peer' ? 'peer' : 'friend', card: r.card,
        theirRoutes: (r.theirRoutes ?? []).slice(0, 3), myBoxes: (r.myBoxes ?? []).slice(0, 3), since: r.since ?? Date.now(), sessions: have?.sessions, unread: 0, lastAt: 0,
        ...(r.profile ? { profile: r.profile } : {}) }
      this.messages[r.account] ??= []
      added++
    }
    for (const g of snap.groups ?? []) {
      if (!g?.id || this.groups[g.id]) continue
      this.groups[g.id] = { ...g, unread: 0 }
      this.messages[convOf(g.id)] ??= []
    }
    this.synced = true
    this.note(`synced from my other device: ${added} friends, ${(snap.groups ?? []).length} groups`)
    await this.save()
    // Mail that arrived before we knew these mailboxes: read it again.
    for (const s of this.servers) if (this.eligible(s)) setTimeout(() => this.serial(() => this.fetchAll(s)).catch(() => {}), 0)
  }

  /** A copy of something I sent from another device: show it here as mine. */
  private async applySent(p: Payload) {
    let inner: Payload
    try { inner = JSON.parse(p.inner ?? '') } catch { return }
    if (!payloadOk(inner) || inner.from !== this.me || typeof p.conv !== 'string') return
    const conv = p.conv
    const list = this.messages[conv] ?? []
    if (inner.k === 'msg' || inner.k === 'gmsg') {
      if (list.some((m) => m.id === inner.id)) return
      this.messages[conv] = [...list, { id: inner.id, from: this.me, text: String(inner.text ?? '').slice(0, 4000), ts: inner.ts, status: 'sent', ...(inner.reply_to ? { reply_to: inner.reply_to } : {}),
        ...(inner.att?.length ? { att: inner.att.map((a) => ({ ...a, state: 'failed' as const, error: 'Sent from your other device' })) } : {}) }]
    } else {
      const m = list.find((x) => x.id === inner.target && x.from === this.me)
      if (!m && inner.k !== 'react' && inner.k !== 'greact') return
      if (inner.k === 'edit' || inner.k === 'gedit') { if (m && inner.text) { m.text = inner.text.slice(0, 4000); m.edited = inner.ts } }
      else if (inner.k === 'delete' || inner.k === 'gdelete') { this.messages[conv] = list.filter((x) => x !== m); await this.saveMsgs(conv); return }
      else if ((inner.k === 'react' || inner.k === 'greact') && reactionOk(inner.emoji)) {
        const t = list.find((x) => x.id === inner.target)
        if (t) t.reactions = toggleReaction(t.reactions, inner.emoji, this.me, inner.on !== false)
      }
      this.messages[conv] = [...(this.messages[conv] ?? [])]
    }
    await this.saveMsgs(conv)
  }

  private async receive(s: ServerState, envs: { id: number; mailbox_id: string; msg_id: string; body: string }[]) {
    const done: number[] = []
    for (const e of envs) {
      try {
        const outer = JSON.parse(new TextDecoder().decode(b64d(e.body))) as Outer
        const route = this.routes.find((r) => r.host === s.hostPort)
        let p: Payload | null = null
        let f = this.friendByBox(s.hostPort, e.mailbox_id)
        if (f) {
          p = this.openFrom(f, outer)
        } else if (!this.friendByBox(s.hostPort, e.mailbox_id) && !this.groupByBox(s.hostPort, e.mailbox_id) && this.otherDevices().length && route?.requestBox !== e.mailbox_id
          && !this.linkBoxes.some((b) => b.host === s.hostPort && b.mailbox === e.mailbox_id) && this.myPart(outer)) {
          // A mailbox I don't know: maybe my other device writes to me (self mailbox, before I knew it).
          try {
            f = this.self()
            p = this.openFrom(f, outer)
            if (p.from !== this.me) { p = null; f = undefined }
            else if (!f.myBoxes.some((b) => b.host === s.hostPort && b.mailbox === e.mailbox_id)) { f.myBoxes = [...f.myBoxes, { host: s.hostPort, fp: s.fp, mailbox: e.mailbox_id, token: '' }] }
          } catch (err) {
            if (!this.synced) { this.note('waiting for my other device before opening ' + e.msg_id); continue } // keep it: after the sync it may open
            throw err
          }
        } else if (this.groupByBox(s.hostPort, e.mailbox_id)) {
          // A group mailbox is shared by the group: the sender isn't on the envelope (sealed), so try
          // each member's session (≤ 9). Wrong sessions fail without changing state.
          const g = this.groupByBox(s.hostPort, e.mailbox_id)!
          const got = this.trialDecrypt(g, outer)
          if (!got) throw new Error('no member session opens it')
          f = got.f
          p = got.p
        } else if ((route?.requestBox === e.mailbox_id || this.linkBoxes.some((b) => b.host === s.hostPort && b.mailbox === e.mailbox_id)) && outer.c && this.myPart(outer)?.o === 0) {
          const ib = this.device.inbound(outer.c, this.myPart(outer)!.b)
          p = JSON.parse(ib.plaintext)
          const from = p && cardOk(p.card, p.from) ? cardDevices(p.card).find((d) => d.curve === outer.c) : undefined
          if (payloadOk(p) && p.k === 'req' && from && p.from !== this.me) {
            const existing = this.friends[p.from]
            const sessions = { [from.id]: ib.session().pickle(this.pickleKey) }
            if (!existing || existing.state === 'incoming') {
              this.friends[p.from] = { account: p.from, name: (p.name ?? '').slice(0, 64) || p.from.slice(0, 12), state: 'incoming', card: p.card!,
                theirRoutes: (p.routes ?? []).slice(0, 3), myBoxes: [], since: Date.now(), via: s.server.name, sessions, unread: 0, lastAt: Date.now() }
              this.note('friend request from ' + this.friends[p.from].name)
            } else if (existing.state === 'outgoing') {
              // Both asked at once: treat theirs as the acceptance.
              existing.theirRoutes = (p.routes ?? []).slice(0, 3)
              existing.card = newerCard(existing.card, p.card!)!
              existing.sessions = { ...(existing.sessions ?? {}), ...sessions }
              await this.becomeFriends(existing)
            }
          }
          p = null
        }
        if (p && f) await this.handle(f, p)
        done.push(e.id)
      } catch (err) {
        this.note('could not open envelope ' + e.msg_id + ': ' + err)
        done.push(e.id) // undecryptable: drop it, it will never open
      }
    }
    await this.save()
    if (done.length) await s.conn.request('mailbox.ack', { ids: done, device: this.deviceId }).catch(() => {})
  }

  private async handle(f: Friend, p: Payload) {
    if (!payloadOk(p) || p.from !== f.account) { this.note('dropped a message with a bad signature'); return }
    if (p.k === 'devices') { if (cardOk(p.card, f.account)) f.card = newerCard(f.card, p.card)!; return }
    if (f.state === 'self') {
      if (p.k === 'sync') await this.applySync(p)
      else if (p.k === 'sent') await this.applySent(p)
      return
    }
    switch (p.k) {
      case 'accept':
        if (f.state === 'outgoing') {
          f.theirRoutes = (p.routes ?? []).slice(0, 3)
          if (p.name) f.name = p.name.slice(0, 64)
          await this.becomeFriends(f)
        }
        break
      case 'routes':
        f.theirRoutes = (p.routes ?? []).slice(0, 3)
        break
      case 'bye':
        await this.forget(f.account, false)
        break
      case 'edit':
      case 'delete': {
        // Only the author's own messages: p.from is checked by the signature above.
        const list = this.messages[f.account] ?? []
        const m = list.find((x) => x.id === p.target && x.from === p.from)
        if (f.state !== 'friend' || typeof p.target !== 'string') return
        if (p.k === 'delete') {
          // Remember it: over several inboxes the delete can arrive before the message itself.
          f.deleted = [...(f.deleted ?? []), p.target].slice(-200)
          if (m) this.messages[f.account] = list.filter((x) => x !== m)
          await this.save()
        }
        if (!m) return
        if (p.k === 'edit' && typeof p.text === 'string' && p.text.trim() && Math.min(p.ts, Date.now()) > (m.edited ?? 0)) { m.text = p.text.slice(0, 4000); m.edited = Math.min(p.ts, Date.now()); this.messages[f.account] = [...list] }
        await this.saveMsgs(f.account)
        break
      }
      case 'group': await this.applyGroupDoc(f, p); break
      case 'gjoin': {
        // A member opened their group mailboxes: the owner records them and republishes.
        const g = typeof p.group === 'string' ? this.groups[p.group] : undefined
        if (!g || g.owner !== this.me) return
        const m = g.members.find((x) => x.account === p.from)
        if (!m) return
        m.routes = (p.routes ?? []).slice(0, 3)
        await this.publishGroup(g)
        break
      }
      case 'gleave': {
        const g = typeof p.group === 'string' ? this.groups[p.group] : undefined
        if (!g || !g.members.some((x) => x.account === p.from)) return
        g.members = g.members.filter((x) => x.account !== p.from)
        if (g.owner === p.from) g.owner = g.members[0]?.account ?? this.me // oldest remaining member takes over
        this.sysNote(g, `${f.name} left the group`)
        if (g.owner === this.me) await this.publishGroup(g)
        this.groups = { ...this.groups }
        await this.save()
        break
      }
      case 'gmsg':
      case 'gedit':
      case 'gdelete':
      case 'greact': {
        const g = typeof p.group === 'string' ? this.groups[p.group] : undefined
        if (!g || !g.members.some((x) => x.account === p.from)) return
        const conv = convOf(g.id)
        const list = this.messages[conv] ?? []
        if (p.k === 'gmsg') {
          if (typeof p.text !== 'string' || list.some((m) => m.id === p.id)) return
          const att: DmAttachment[] = cleanRefs(p.att).map((a) => ({ ...a, state: 'pending' }))
          this.messages[conv] = [...list, { id: p.id, from: p.from, text: p.text.slice(0, 4000), ts: Math.min(p.ts, Date.now()), reply_to: p.reply_to, ...(att.length ? { att } : {}) }].slice(-2000)
          if (att.length) queueMicrotask(() => this.fetchAttachments(conv, p.id))
          g.unread++
          g.lastAt = Date.now()
          this.groups = { ...this.groups }
          this.onGroupMessage?.(g, f, p)
        } else {
          const m = list.find((x) => x.id === p.target)
          if (!m) return
          if (p.k === 'greact') { if (!reactionOk(p.emoji)) return; m.reactions = toggleReaction(m.reactions, p.emoji, p.from, p.on !== false) }
          else if (m.from !== p.from) return // edits and deletes: own messages only
          else if (p.k === 'gedit' && typeof p.text === 'string' && p.text.trim()) { m.text = p.text.slice(0, 4000); m.edited = Math.min(p.ts, Date.now()) }
          else if (p.k === 'gdelete') { this.messages[conv] = list.filter((x) => x !== m); await this.saveMsgs(conv); return }
          this.messages[conv] = [...list]
        }
        await this.saveMsgs(conv)
        await this.save()
        break
      }
      case 'react': {
        if (f.state !== 'friend' || typeof p.target !== 'string' || !reactionOk(p.emoji)) return
        const list = this.messages[f.account] ?? []
        const m = list.find((x) => x.id === p.target)
        if (!m) return
        m.reactions = toggleReaction(m.reactions, p.emoji, p.from, p.on !== false)
        this.messages[f.account] = [...list]
        await this.saveMsgs(f.account)
        break
      }
      case 'profile': {
        if (f.state !== 'friend' || typeof p.name !== 'string') return
        if (f.profile && f.profile.at >= p.ts) return // an older one arriving late
        const ref = cleanRefs(p.att).find((a) => inlineImage(a.mime) && a.size <= 4 << 20)
        const str = (v: unknown, n: number) => (typeof v === 'string' && v ? v.slice(0, n) : undefined)
        f.profile = { name: p.name.slice(0, 64), pronouns: str(p.prof?.pronouns, 40), accent: str(p.prof?.accent, 16),
          avatar: ref ? (f.profile?.avatar?.sha === ref.sha ? f.profile.avatar : { ...ref, state: 'pending' }) : undefined, at: Math.min(p.ts, Date.now()) }
        if (f.profile.name) f.name = f.profile.name
        this.friends = { ...this.friends }
        await this.save()
        if (f.profile.avatar?.state === 'pending') queueMicrotask(() => this.fetchProfilePicture(f.account))
        break
      }
      case 'msg': {
        if (f.state !== 'friend' || typeof p.text !== 'string') return
        const list = this.messages[f.account] ?? []
        if (list.some((m) => m.id === p.id) || f.deleted?.includes(p.id)) return
        const att: DmAttachment[] = cleanRefs(p.att).map((a) => ({ ...a, state: 'pending' }))
        this.messages[f.account] = [...list, { id: p.id, from: p.from, text: p.text.slice(0, 4000), ts: Math.min(p.ts, Date.now()), reply_to: p.reply_to, ...(att.length ? { att } : {}) }].slice(-2000)
        if (att.length) queueMicrotask(() => this.fetchAttachments(f.account, p.id))
        f.unread++
        f.lastAt = Date.now()
        this.onMessage?.(f, p)
        await this.saveMsgs(f.account)
        break
      }
    }
  }

  /** Called on every new group message (notifications). */
  onGroupMessage?: (g: Group, from: Friend, p: Payload) => void

  /** A local line in the conversation ("X left the group"); never sent. */
  private sysNote(g: Group, text: string) {
    const conv = convOf(g.id)
    this.messages[conv] = [...(this.messages[conv] ?? []), { id: 'sys-' + rid(), from: '', text, ts: Date.now() }]
    this.saveMsgs(conv)
  }

  // ---------- group DMs ----------

  /** The membership document arrived (from the owner): store it, make peers for non-friends, join if new. */
  private async applyGroupDoc(f: Friend, p: Payload) {
    if (typeof p.group !== 'string' || typeof p.gname !== 'string' || !Array.isArray(p.members) || typeof p.version !== 'number') return
    const cur = this.groups[p.group]
    if (cur ? p.from !== cur.owner || p.version <= cur.version : p.from !== p.owner) return
    const members = p.members.slice(0, MAX_GROUP).filter((m) => m && typeof m.account === 'string' && cardOk(m.card, m.account))
      .map((m) => ({ account: m.account, name: String(m.name ?? '').slice(0, 64) || m.account.slice(0, 12), card: m.card, routes: (m.routes ?? []).slice(0, 3) }))
    if (!members.some((m) => m.account === this.me)) {
      // Removed (or never in it): forget the group and close my group mailboxes.
      if (cur) await this.dropGroup(cur)
      return
    }
    const g: Group = cur ?? { id: p.group, name: '', owner: p.owner!, version: 0, members: [], myBoxes: [], unread: 0, lastAt: Date.now() }
    const before = new Set(g.members.map((m) => m.account))
    g.name = p.gname.slice(0, 64)
    g.owner = typeof p.owner === 'string' && members.some((m) => m.account === p.owner) ? p.owner : g.owner
    g.version = p.version
    g.members = members
    for (const m of members) {
      if (m.account === this.me) continue
      const fr = this.friends[m.account]
      if (!fr) this.friends[m.account] = { account: m.account, name: m.name, state: 'peer', card: m.card, theirRoutes: m.routes, myBoxes: [], since: Date.now(), unread: 0, lastAt: 0 }
      else if (fr.state === 'peer') { fr.theirRoutes = m.routes.length ? m.routes : fr.theirRoutes; fr.card = m.card; fr.name = m.name }
      if (cur && !before.has(m.account)) this.sysNote(g, `${m.name} joined the group`)
    }
    this.groups = { ...this.groups, [g.id]: g }
    if (!cur) {
      this.messages[convOf(g.id)] ??= []
      this.sysNote(g, `${f.name} added you to the group`)
      // Join: open my group mailboxes and tell the owner where to reach me.
      g.myBoxes = await this.openBoxes('group')
      if (g.myBoxes.length) this.queue(f, makePayload(this.keys, { k: 'gjoin', id: rid(), ts: Date.now(), group: g.id, routes: g.myBoxes }))
      this.flush()
    }
    await this.save()
  }

  /** Owner: send the current membership to everyone in it (version+1). */
  private async publishGroup(g: Group, also: string[] = []) {
    g.version++
    const p = makePayload(this.keys, { k: 'group', id: rid(), ts: Date.now(), group: g.id, gname: g.name, owner: g.owner, version: g.version,
      members: $state.snapshot(g.members) as GroupMember[] })
    for (const acc of new Set([...g.members.map((m) => m.account), ...also])) if (acc !== this.me) await this.sendTo(acc, p)
    this.groups = { ...this.groups }
    await this.save()
    this.flush()
  }

  /** Queue a payload to one person: friends through their friend mailboxes, group peers through their
   *  group mailboxes (starting an Olm session first if there is none). */
  private async sendTo(account: string, p: Payload, conv?: string) {
    const f = this.friends[account]
    if (!f || (f.state !== 'friend' && f.state !== 'peer')) return false
    try { this.queue(f, p, conv); return true } catch (e) { this.note('send to ' + f.name + ': ' + e); return false }
  }

  /** Start Olm sessions with every device of f that has none: one-time keys through their mailboxes
   *  (also refreshes their card, so new devices of theirs show up). */
  private async ensureSessions(f: Friend) {
    for (const r of f.theirRoutes) {
      try {
        const c = await this.courier(r.host, r.fp)
        const k = await c.request<{ keys: { device: string; key: string }[]; card: DmCard }>('mailbox.keys.take', { mailbox_id: r.mailbox, token: r.token })
        if (!cardOk(k.card, f.account)) continue
        f.card = newerCard(f.card, k.card)!
        for (const key of k.keys) {
          const d = cardDevices(f.card).find((x) => x.id === key.device)
          if (!d || d.id === this.deviceId || f.sessions?.[d.id]) continue
          this.setSess(f, d.id, this.device.outbound(d.curve, new TextDecoder().decode(b64d(key.key))))
        }
        return true
      } catch (e: any) { this.note('sessions with ' + f.name + ' via ' + r.host + ': ' + (e?.msg ?? e)) }
    }
    return false
  }

  private myMember(boxes: Route[]): GroupMember {
    return { account: this.me, name: this.myName(), card: this.cardNow(), routes: boxes }
  }

  /** Create a group with some of my friends (I'm the owner). Returns the group id. */
  createGroup(name: string, accounts: string[]) {
    return this.serial(async () => {
      const picked = [...new Set(accounts)].filter((a) => this.friends[a]?.state === 'friend')
      if (!picked.length) throw new Error('Pick at least one friend.')
      if (picked.length + 1 > MAX_GROUP) throw new Error(`A group has at most ${MAX_GROUP} people.`)
      const myBoxes = await this.openBoxes('group')
      if (!myBoxes.length) throw new Error('None of your servers keeps DM mailboxes right now.')
      const id = rid()
      const g: Group = { id, name: name.trim().slice(0, 64) || 'New group', owner: this.me, version: 0, myBoxes, unread: 0, lastAt: Date.now(),
        members: [this.myMember(myBoxes), ...picked.map((a) => ({ account: a, name: this.friends[a].name, card: this.friends[a].card, routes: [] }))] }
      this.groups = { ...this.groups, [id]: g }
      this.messages[convOf(id)] = []
      this.sysNote(g, 'You created the group')
      await this.publishGroup(g)
      return id
    })
  }

  /** Owner: add friends to a group. */
  addToGroup(id: string, accounts: string[]) {
    return this.serial(async () => {
      const g = this.groups[id]
      if (!g || g.owner !== this.me) throw new Error('Only the group owner can add people.')
      const add = accounts.filter((a) => this.friends[a]?.state === 'friend' && !g.members.some((m) => m.account === a))
      if (g.members.length + add.length > MAX_GROUP) throw new Error(`A group has at most ${MAX_GROUP} people.`)
      for (const a of add) g.members.push({ account: a, name: this.friends[a].name, card: this.friends[a].card, routes: [] })
      await this.publishGroup(g)
    })
  }

  /** Owner: remove someone (they get the new membership without themselves and drop the group). */
  removeFromGroup(id: string, account: string) {
    return this.serial(async () => {
      const g = this.groups[id]
      if (!g || g.owner !== this.me || account === this.me) return
      g.members = g.members.filter((m) => m.account !== account)
      await this.publishGroup(g, [account])
    })
  }

  /** Owner: rename. */
  renameGroup(id: string, name: string) {
    return this.serial(async () => {
      const g = this.groups[id]
      if (!g || g.owner !== this.me || !name.trim()) return
      g.name = name.trim().slice(0, 64)
      await this.publishGroup(g)
    })
  }

  /** Leave a group: tell everyone, close my group mailboxes, forget it here. */
  leaveGroup(id: string) {
    return this.serial(async () => {
      const g = this.groups[id]
      if (!g) return
      const p = makePayload(this.keys, { k: 'gleave', id: rid(), ts: Date.now(), group: id })
      for (const m of g.members) if (m.account !== this.me) await this.sendTo(m.account, p)
      await this.flushNow(true)
      await this.dropGroup(g)
    })
  }

  private async dropGroup(g: Group) {
    for (const b of g.myBoxes) {
      const s = this.servers.find((x) => x.hostPort === b.host)
      await s?.conn.request('mailbox.close', { id: b.mailbox }).catch(() => {})
    }
    const { [g.id]: _, ...rest } = this.groups
    this.groups = rest
    delete this.messages[convOf(g.id)]
    await this.kv.set(this.msgKey(convOf(g.id)), [])
    // Peers I share no group with any more are forgotten (no session kept with strangers).
    for (const f of Object.values(this.friends)) if (f.state === 'peer' && !Object.values(this.groups).some((x) => x.members.some((m) => m.account === f.account))) delete this.friends[f.account]
    await this.save()
  }

  /** Send a text to a group (fan-out: encrypted once per member). */
  sendGroup(id: string, text: string, replyTo?: string) {
    return this.serial(async () => {
      const g = this.groups[id]
      if (!g) throw new Error('This group is gone.')
      const conv = convOf(id)
      const p = makePayload(this.keys, { k: 'gmsg', id: rid(), ts: Date.now(), group: id, text, reply_to: replyTo })
      const others = g.members.filter((m) => m.account !== this.me)
      this.messages[conv] = [...(this.messages[conv] ?? []), { id: p.id, from: this.me, text, ts: p.ts, reply_to: replyTo, status: 'queued', delivered: 0, routes: others.length }]
      g.lastAt = Date.now()
      for (const m of others) await this.sendTo(m.account, p, conv)
      await this.save(); await this.saveMsgs(conv); this.flush()
    })
  }

  /** Send files to a group: encrypted once, the same sealed bytes uploaded into one mailbox per
   *  person (each gets their own copy to fetch and free), with an optional text. */
  sendGroupFiles(id: string, files: OutFile[], text = '') {
    return this.serial(async () => {
      const g = this.groups[id]
      if (!g) throw new Error('This group is gone.')
      if (!files.length || files.length > MAX_FILES) throw new Error(`Send 1 to ${MAX_FILES} files at a time.`)
      const conv = convOf(id)
      const sealed = await Promise.all(files.map(async (f) => ({ f, s: await sealFile(f.bytes) })))
      for (const { f, s } of sealed) await this.kv.set('dmf:' + s.sha, { name: f.name, mime: f.mime, bytes: f.bytes })
      const msgId = rid()
      const ts = Date.now()
      const others = g.members.filter((m) => m.account !== this.me)
      let reached = 0
      for (const m of others) {
        const rec = this.friends[m.account]
        if (!rec) continue
        const att: AttachRef[] = []
        for (const { f, s } of sealed) {
          let blob: AttachRef['blob'] | null = null
          for (const r of rec.theirRoutes) { try { blob = { host: r.host, fp: r.fp, id: await this.putBlob(r, s.cipher) }; break } catch (e: any) { this.note(`file for ${rec.name}: ${e?.msg ?? e?.message ?? e}`) } }
          if (!blob) break
          att.push({ name: f.name.slice(0, 255), mime: (f.mime || 'application/octet-stream').slice(0, 128), size: f.bytes.length, sha: s.sha, blob, key: s.key, iv: s.iv, ...(f.kind ? { kind: f.kind } : {}) })
        }
        if (att.length !== sealed.length) continue // couldn't upload for this person right now
        if (await this.sendTo(m.account, makePayload(this.keys, { k: 'gmsg', id: msgId, ts, group: id, text, att }), conv)) reached++
      }
      if (!reached && others.length) throw new Error('Could not upload the files for anyone right now. Try again later.')
      const mine: DmAttachment[] = sealed.map(({ f, s }) => ({ name: f.name, mime: f.mime || 'application/octet-stream', size: f.bytes.length, sha: s.sha, blob: { host: '', fp: '', id: 'local' }, key: s.key, iv: s.iv, state: 'ready', ...(f.kind ? { kind: f.kind } : {}) }))
      this.messages[conv] = [...(this.messages[conv] ?? []), { id: msgId, from: this.me, text, ts, att: mine, status: 'queued', delivered: 0, routes: others.length }]
      g.lastAt = Date.now()
      await this.save(); await this.saveMsgs(conv); this.flush()
    })
  }

  /** Edit / delete my message, or toggle a reaction, in a group. */
  groupAction(id: string, msgId: string, action: { edit?: string; del?: boolean; emoji?: string }) {
    return this.serial(async () => {
      const g = this.groups[id]
      const conv = convOf(id)
      const list = this.messages[conv] ?? []
      const m = list.find((x) => x.id === msgId)
      if (!g || !m) return
      let p: Payload
      if (action.emoji) {
        if (!reactionOk(action.emoji)) return
        const on = !(m.reactions?.[action.emoji] ?? []).includes(this.me)
        m.reactions = toggleReaction(m.reactions, action.emoji, this.me, on)
        p = makePayload(this.keys, { k: 'greact', id: rid(), ts: Date.now(), group: id, target: msgId, emoji: action.emoji, on })
        this.messages[conv] = [...list]
      } else if (m.from !== this.me) return
      else if (action.del) {
        this.messages[conv] = list.filter((x) => x !== m)
        p = makePayload(this.keys, { k: 'gdelete', id: rid(), ts: Date.now(), group: id, target: msgId })
      } else {
        const t = (action.edit ?? '').trim()
        if (!t || t === m.text) return
        m.text = t.slice(0, 4000); m.edited = Date.now()
        this.messages[conv] = [...list]
        p = makePayload(this.keys, { k: 'gedit', id: rid(), ts: Date.now(), group: id, target: msgId, text: m.text })
      }
      for (const mm of g.members) if (mm.account !== this.me) await this.sendTo(mm.account, p)
      await this.save(); await this.saveMsgs(conv); this.flush()
    })
  }

  markGroupRead(id: string) {
    const g = this.groups[id]
    if (g && g.unread) { g.unread = 0; this.groups = { ...this.groups }; this.save() }
  }

  /** Called on every new incoming DM (notifications). */
  onMessage?: (f: Friend, p: Payload) => void

  private async becomeFriends(f: Friend) {
    f.state = 'friend'
    f.since = Date.now()
    this.note('now friends with ' + f.name)
    setTimeout(() => this.shareProfiles(), 0)
  }

  /** Where my DM profile comes from (the app's main profile). */
  profileSource?: () => Promise<MyDmProfile | null>

  /** Send my profile (name, pronouns, picture) to every friend who doesn't have the current one. */
  shareProfiles() {
    return this.serial(async () => {
      const mine = await this.profileSource?.().catch(() => null)
      if (!mine) return
      const pic = mine.avatar ? await sealFile(mine.avatar.bytes) : null
      const fp = canonical({ n: mine.name, p: mine.pronouns ?? '', a: mine.accent ?? '', s: pic?.sha ?? '' })
      let changed = false
      for (const f of Object.values(this.friends)) {
        if (f.state !== 'friend' || f.profileSent === fp || !f.theirRoutes.length) continue
        const att: AttachRef[] = []
        if (pic && mine.avatar) {
          let blob: AttachRef['blob'] | null = null
          for (const r of f.theirRoutes) { try { blob = { host: r.host, fp: r.fp, id: await this.putBlob(r, pic.cipher) }; break } catch (e: any) { this.note('profile picture to ' + f.name + ': ' + (e?.msg ?? e?.message ?? e)) } }
          if (!blob) continue // try again later
          att.push({ name: 'avatar', mime: mine.avatar.mime, size: mine.avatar.bytes.length, sha: pic.sha, blob, key: pic.key, iv: pic.iv })
        }
        this.queue(f, makePayload(this.keys, { k: 'profile', id: rid(), ts: Date.now(), name: mine.name.slice(0, 64), prof: { pronouns: mine.pronouns, accent: mine.accent }, att }))
        f.profileSent = fp
        changed = true
      }
      if (changed) { await this.save(); this.flush() }
    })
  }

  /** A friend's profile picture (decrypted bytes on this device), or null. */
  async profilePicture(account: string) {
    const a = this.friends[account]?.profile?.avatar
    return a?.state === 'ready' ? this.fileBytes(a.sha) : null
  }

  private async fetchProfilePicture(account: string) {
    const f = this.friends[account]
    const a = f?.profile?.avatar
    if (!a || a.state === 'ready') return
    await this.fetchRef(a)
    this.friends = { ...this.friends }
    await this.save()
  }

  /** Toggle my reaction on a message (both sides see it). */
  react(account: string, id: string, emoji: string) {
    return this.serial(async () => {
      const f = this.friends[account]
      const list = this.messages[account] ?? []
      const m = list.find((x) => x.id === id)
      if (!f || f.state !== 'friend' || !m || !reactionOk(emoji)) return
      const on = !(m.reactions?.[emoji] ?? []).includes(this.me)
      m.reactions = toggleReaction(m.reactions, emoji, this.me, on)
      this.messages[account] = [...list]
      this.queue(f, makePayload(this.keys, { k: 'react', id: rid(), ts: Date.now(), target: id, emoji, on }))
      await this.save(); await this.saveMsgs(account); this.flush()
    })
  }

  /** Open a mailbox for a friend on each of my routes; returns the routes (with tokens) to give them. */
  private async openBoxes(kind: 'friend' | 'group' | 'self' = 'friend'): Promise<Route[]> {
    const out: Route[] = []
    for (const r of this.routes) {
      const s = this.servers.find((x) => x.hostPort === r.host && x.status === 'ready')
      if (!s) continue
      const tok = crypto.getRandomValues(new Uint8Array(32))
      try {
        const { id } = await s.conn.request<{ id: string }>('mailbox.open', { kind, token_hash: b64e(sha256(tok)) })
        out.push({ host: r.host, fp: r.fp, mailbox: id, token: b64e(tok) })
      } catch (e: any) { this.note('open mailbox on ' + r.host + ': ' + (e?.msg ?? e)) }
    }
    return out
  }

  /** A new inbox route: open a mailbox there for every friend and tell them all my routes. */
  private async announceRoute(s: ServerState) {
    for (const f of Object.values(this.friends)) {
      if (f.state !== 'friend' || f.myBoxes.some((b) => b.host === s.hostPort)) continue
      const tok = crypto.getRandomValues(new Uint8Array(32))
      try {
        const { id } = await s.conn.request<{ id: string }>('mailbox.open', { kind: 'friend', token_hash: b64e(sha256(tok)) })
        f.myBoxes = [...f.myBoxes, { host: s.hostPort, fp: s.fp, mailbox: id, token: b64e(tok) }]
        this.queue(f, makePayload(this.keys, { k: 'routes', id: rid(), ts: Date.now(), routes: f.myBoxes }))
      } catch (e: any) { this.note('announce route to ' + f.name + ': ' + (e?.msg ?? e)) }
    }
  }

  /** A server where this friend is a member (for their avatar and online status), if any. */
  sharedServer(account: string) {
    return this.servers.find((s) => s.members[account] && s.status === 'ready')
  }

  private myName(s?: ServerState) {
    return (s?.profiles[s.token]?.name ?? this.servers.find((x) => x.token === this.me)?.profiles[this.me]?.name ?? '').slice(0, 64)
  }

  /** Send a friend request to a member of a shared server. */
  sendRequest(s: ServerState, to: string) {
    return this.serial(async () => {
      if (to === this.me) throw new Error("That's you.")
      if (this.friends[to]?.state === 'friend') throw new Error('You are already friends.')
      if (!this.routes.length) throw new Error('None of your servers keeps DM mailboxes yet, so friends could not reach you. Ask a host to turn them on.')
      const k = await s.conn.request<{ keys: { device: string; key: string }[]; card: DmCard }>('friend.keys', { to })
      if (!cardOk(k.card, to)) throw new Error("Their DM keys don't check out.")
      const boxes = await this.openBoxes()
      if (!boxes.length) throw new Error('Could not open a mailbox for them on your servers.')
      const p = makePayload(this.keys, { k: 'req', id: rid(), ts: Date.now(), name: this.myName(s), card: this.cardNow(), routes: boxes })
      const { outer, sessions } = this.sealRequest(k.card, k.keys, p)
      await s.conn.request('friend.request', { to, msg_id: p.id, body: b64e(utf8ToBytes(JSON.stringify(outer))) })
      this.friends[to] = { account: to, name: s.displayName(to), state: 'outgoing', card: k.card, theirRoutes: [], myBoxes: boxes, since: Date.now(),
        via: s.server.name, sessions, unread: 0, lastAt: Date.now() }
      await this.save()
    })
  }

  accept(account: string) {
    return this.serial(async () => {
      const f = this.friends[account]
      if (!f || f.state !== 'incoming') return
      f.myBoxes = await this.openBoxes()
      if (!f.myBoxes.length) throw new Error('Could not open a mailbox for them on your servers.')
      const p = makePayload(this.keys, { k: 'accept', id: rid(), ts: Date.now(), name: this.myName(), routes: f.myBoxes })
      await this.becomeFriends(f)
      this.queue(f, p)
      await this.save()
      this.flush()
    })
  }

  /** Decline a request or remove a friend: their mailboxes are closed on my servers (they're blocked there). */
  forget(account: string, tell = true) {
    const run = async () => {
      const f = this.friends[account]
      if (!f) return
      if (tell && f.state === 'friend') {
        this.queue(f, makePayload(this.keys, { k: 'bye', id: rid(), ts: Date.now() }))
        await this.flushNow(true)
      }
      for (const b of f.myBoxes) {
        const s = this.servers.find((x) => x.hostPort === b.host)
        await s?.conn.request('mailbox.close', { id: b.mailbox }).catch(() => {})
      }
      delete this.friends[account]
      this.outbox = this.outbox.filter((o) => o.friend !== account)
      await this.save()
    }
    return tell ? this.serial(run) : run()
  }

  /** Send files (each encrypted and uploaded to one of their inboxes) with an optional text. */
  sendFiles(account: string, files: OutFile[], text = '') {
    return this.serial(async () => {
      const f = this.friends[account]
      if (!f || f.state !== 'friend') throw new Error('Not friends.')
      if (!files.length || files.length > MAX_FILES) throw new Error(`Send 1 to ${MAX_FILES} files at a time.`)
      if (!f.theirRoutes.length) throw new Error(`${f.name} has no inbox right now. Try again later.`)
      const att: DmAttachment[] = []
      for (const file of files) {
        const sealed = await sealFile(file.bytes)
        let blob: AttachRef['blob'] | null = null
        let lastErr = ''
        for (const r of f.theirRoutes) {
          try { blob = { host: r.host, fp: r.fp, id: await this.putBlob(r, sealed.cipher) }; break } catch (e: any) { lastErr = e?.msg ?? e?.message ?? String(e) }
        }
        if (!blob) throw new Error(`Could not upload ${file.name}: ${lastErr}`)
        await this.kv.set('dmf:' + sealed.sha, { name: file.name, mime: file.mime, bytes: file.bytes })
        att.push({ name: file.name.slice(0, 255), mime: (file.mime || 'application/octet-stream').slice(0, 128), size: file.bytes.length, sha: sealed.sha, blob, key: sealed.key, iv: sealed.iv, state: 'ready', ...(file.kind ? { kind: file.kind } : {}) })
      }
      const p = makePayload(this.keys, { k: 'msg', id: rid(), ts: Date.now(), text, att: att.map(({ state, error, ...ref }) => ref) })
      this.messages[account] = [...(this.messages[account] ?? []), { id: p.id, from: this.me, text, ts: p.ts, att, status: 'queued', delivered: 0, routes: f.theirRoutes.length }]
      f.lastAt = Date.now()
      this.queue(f, p)
      await this.save()
      await this.saveMsgs(account)
      this.flush()
    })
  }

  /** Upload an encrypted blob into one of their mailboxes (the mailbox token is the permission). */
  private async putBlob(r: Route, cipher: Uint8Array): Promise<string> {
    const auth = `Mailbox ${r.mailbox}:${r.token}`
    const body = new Blob([cipher as BlobPart], { type: 'application/octet-stream' })
    const insecure = isLoopback(r.host) && typeof location !== 'undefined' && location.protocol === 'http:'
    if (isTauri() && !insecure) {
      const res = await desktopPost(r.host, r.fp, '/api/mailbox/blob', auth, body)
      if (!res.ok) throw res.json
      return res.json.id
    }
    const res = await fetch(`${insecure ? 'http' : 'https'}://${r.host}/api/mailbox/blob`, { method: 'POST', headers: { Authorization: auth }, body })
    const j = await res.json()
    if (!res.ok) throw j
    return j.id
  }

  /** The bytes of an attachment kept on this device. */
  async fileBytes(sha: string) { return this.kv.get<{ name: string; mime: string; bytes: Uint8Array }>('dmf:' + sha) }

  /** Download, decrypt and keep the pending attachments of one message, then free the blobs. */
  async fetchAttachments(account: string, msgId: string) {
    const m = this.messages[account]?.find((x) => x.id === msgId)
    if (!m?.att) return
    for (const a of m.att) await this.fetchRef(a)
    this.messages[account] = [...this.messages[account]]
    await this.saveMsgs(account)
  }

  /** Download + decrypt one attachment into the KV (no-op when it's there), then free the blob. */
  private async fetchRef(a: DmAttachment) {
    if (a.state === 'ready') return
    try {
      if (!(await this.fileBytes(a.sha))) {
        const s = this.servers.find((x) => x.hostPort === a.blob.host && x.status === 'ready')
        if (!s) { a.error = 'waiting for ' + a.blob.host; return }
        const res = await fetch(`${s.baseUrl()}/api/mailbox/blob/${encodeURIComponent(a.blob.id)}`, { headers: { Authorization: 'Bearer ' + s.conn.sessionToken } })
        if (res.status === 404) { a.state = 'failed'; a.error = 'expired on the server'; return }
        if (!res.ok) { a.error = 'server answered ' + res.status; return }
        const plain = await openFile(new Uint8Array(await res.arrayBuffer()), a)
        await this.kv.set('dmf:' + a.sha, { name: a.name, mime: a.mime, bytes: plain })
        s.conn.request('mailbox.blob.delete', { ids: [a.blob.id] }).catch(() => {})
      }
      a.state = 'ready'; a.error = undefined
    } catch (e: any) {
      a.state = 'failed'; a.error = e?.message ?? String(e)
      this.note('attachment ' + a.name + ': ' + a.error)
    }
  }

  /** Retry attachments that couldn't be fetched yet (server offline at the time). */
  private retryAttachments() {
    for (const [acc, list] of Object.entries(this.messages))
      for (const m of list) if (m.att?.some((a) => a.state === 'pending')) this.fetchAttachments(acc, m.id).catch(() => {})
    for (const f of Object.values(this.friends)) if (f.profile?.avatar?.state === 'pending') this.fetchProfilePicture(f.account).catch(() => {})
  }

  /** The safety number of my conversation with a friend (null before their device key is known). */
  safety(account: string) {
    const f = this.friends[account]
    if (!f?.card || !this.device) return null
    return safetyNumber(this.me, account)
  }
  isVerified(account: string) {
    const f = this.friends[account]
    return f?.verifiedKey === 'v2' // safety numbers v2 = account keys; older marks were tied to one device key
  }
  async setVerified(account: string, on: boolean) {
    const f = this.friends[account]
    if (!f) return
    f.verifiedKey = on ? 'v2' : undefined
    this.friends = { ...this.friends }
    await this.save()
  }

  /** Change the text of one of my messages (both sides). */
  editMessage(account: string, id: string, text: string) {
    return this.serial(async () => {
      const f = this.friends[account]
      const list = this.messages[account] ?? []
      const m = list.find((x) => x.id === id && x.from === this.me)
      const t = text.trim()
      if (!f || f.state !== 'friend' || !m || !t || t === m.text) return
      m.text = t.slice(0, 4000); m.edited = Date.now()
      this.messages[account] = [...list]
      this.queue(f, makePayload(this.keys, { k: 'edit', id: rid(), ts: Date.now(), target: id, text: m.text }))
      await this.save(); await this.saveMsgs(account); this.flush()
    })
  }

  /** Delete one of my messages (both sides). */
  deleteMessage(account: string, id: string) {
    return this.serial(async () => {
      const f = this.friends[account]
      const list = this.messages[account] ?? []
      const m = list.find((x) => x.id === id && x.from === this.me)
      if (!f || !m) return
      this.messages[account] = list.filter((x) => x !== m)
      // Still queued? Then it never left: drop it instead of sending a delete.
      // Always send the delete: the message may be on its way right now (a delivery in flight).
      if (f.state === 'friend') this.queue(f, makePayload(this.keys, { k: 'delete', id: rid(), ts: Date.now(), target: id }))
      await this.save(); await this.saveMsgs(account); this.flush()
    })
  }

  send(account: string, text: string, replyTo?: string) {
    return this.serial(async () => {
      const f = this.friends[account]
      if (!f || f.state !== 'friend') throw new Error('Not friends.')
      const p = makePayload(this.keys, { k: 'msg', id: rid(), ts: Date.now(), text, reply_to: replyTo })
      this.messages[account] = [...(this.messages[account] ?? []), { id: p.id, from: this.me, text, ts: p.ts, reply_to: replyTo, status: 'queued', delivered: 0, routes: f.theirRoutes.length }]
      f.lastAt = Date.now()
      this.queue(f, p)
      await this.save()
      await this.saveMsgs(account)
      this.flush()
    })
  }

  markRead(account: string) {
    const f = this.friends[account]
    if (f && f.unread) { f.unread = 0; this.save() }
  }

  /** Encrypt now (keeps the ratchet in order) and keep the sealed body until every route took it. */
  /** Queue a payload for f; it is sealed for each of their devices when it goes out (flush). */
  private queue(f: Friend, p: Payload, conv?: string) {
    this.outbox.push({ id: p.id, friend: f.account, payload: JSON.stringify(p), parts: {}, tries: 0, done: [], ...(conv ? { conv } : {}) })
    // My other devices get a copy of what I write, so the conversation looks the same there.
    if (f.state !== 'self' && MIRROR.has(p.k) && this.otherDevices().length && !this.mirrored.has(p.id)) {
      this.mirrored.add(p.id)
      if (this.mirrored.size > 500) this.mirrored = new Set([...this.mirrored].slice(-250))
      const me = this.self()
      if (me.theirRoutes.length) this.outbox.push({ id: rid(), friend: this.me, payload: JSON.stringify(makePayload(this.keys, { k: 'sent', id: rid(), ts: Date.now(), conv: conv ?? f.account, inner: JSON.stringify(p) })), parts: {}, tries: 0, done: [] })
    }
  }

  /** A friend request: one pre-key message per device of theirs that has a key. */
  private sealRequest(card: DmCard, keys: { device: string; key: string }[], p: Payload) {
    const parts: Record<string, Part> = {}
    const sessions: Record<string, string> = {}
    for (const key of keys) {
      const d = cardDevices(card).find((x) => x.id === key.device)
      if (!d || parts[d.id]) continue
      const sess = this.device.outbound(d.curve, new TextDecoder().decode(b64d(key.key)))
      const m = JSON.parse(sess.encrypt(JSON.stringify(p)))
      parts[d.id] = { o: m.type, b: m.body }
      sessions[d.id] = sess.pickle(this.pickleKey)
    }
    if (!Object.keys(parts).length) throw new Error('They have no DM keys there yet. Try again later.')
    const outer: Outer = { v: 2, p: parts, c: this.device.curve25519() }
    return { outer, sessions }
  }

  /** Seal an outbox entry for every device of its recipient that has no part yet (sessions first).
   *  Returns the envelope body, or null when no device can be reached yet. */
  private async seal(o: Outbox, f: Friend): Promise<string | null> {
    if (o.body) return o.body
    o.parts ??= {}
    const want = cardDevices(f.card).filter((d) => d.id !== this.deviceId)
    if (want.some((d) => !f.sessions?.[d.id])) await this.ensureSessions(f)
    for (const d of cardDevices(f.card).filter((x) => x.id !== this.deviceId)) {
      if (o.parts[d.id]) continue
      const sess = this.sess(f, d.id)
      if (!sess) continue
      const m = JSON.parse(sess.encrypt(o.payload!))
      this.setSess(f, d.id, sess)
      o.parts[d.id] = { o: m.type, b: m.body }
    }
    if (!Object.keys(o.parts).length) return null
    const outer: Outer = { v: 2, p: o.parts }
    return b64e(utf8ToBytes(JSON.stringify(outer)))
  }

  private flushing = false
  flush() { this.flushNow().catch((e) => this.note('flush: ' + e)) }

  /** inSerial: called from inside a serial() task (sealing then runs directly instead of queueing behind it). */
  private flushAgain = false
  private async flushNow(inSerial = false) {
    if (this.flushing) { this.flushAgain = true; return } // run once more right after the current one
    this.flushing = true
    try {
      for (const o of [...this.outbox]) {
        const f = this.friends[o.friend]
        if (!f) { this.outbox = this.outbox.filter((x) => x !== o); continue }
        const body = f.theirRoutes.some((r) => !o.done.includes(r.host + '/' + r.mailbox)) ? await (inSerial ? this.seal(o, f) : this.serial(() => this.seal(o, f))).catch((e) => { this.note('seal for ' + f.name + ': ' + e); return null }) : null
        for (const r of f.theirRoutes) {
          if (o.done.includes(r.host + '/' + r.mailbox) || !body) continue
          try {
            await this.deposit(r, o.id, body)
            o.done.push(r.host + '/' + r.mailbox)
          } catch (e: any) { this.note(`deliver to ${r.host}: ${e?.msg ?? e?.code ?? e}`) }
        }
        o.tries++
        const conv = o.conv ?? o.friend
        const msg = this.messages[conv]?.find((m) => m.id === o.id)
        if (msg && o.conv) {
          // Group message: delivered = people reached (routes = people it goes to).
          if (o.done.length && !o.counted) { o.counted = true; msg.delivered = (msg.delivered ?? 0) + 1 }
          msg.status = msg.delivered ? 'sent' : o.tries > 500 ? 'failed' : 'queued'
        } else if (msg) {
          msg.delivered = o.done.length
          msg.routes = f.theirRoutes.length
          msg.status = o.done.length ? 'sent' : o.tries > 500 ? 'failed' : 'queued'
        }
        if ((f.theirRoutes.length && o.done.length >= f.theirRoutes.length) || o.tries > 500) this.outbox = this.outbox.filter((x) => x !== o)
        if (msg) await this.saveMsgs(conv)
      }
      await this.save()
    } finally {
      this.flushing = false
      if (this.flushAgain) { this.flushAgain = false; setTimeout(() => this.flush(), 0) }
    }
  }

  /** Deliver through a courier connection (throwaway key: the host doesn't learn who sends). */
  private async deposit(r: Route, msgId: string, body: string) {
    const c = await this.courier(r.host, r.fp)
    await c.request('mailbox.deposit', { mailbox_id: r.mailbox, token: r.token, msg_id: msgId, body })
  }

  private courier(host: string, fp: string): Promise<Connection> {
    const key = host + '|' + fp
    const have = this.couriers.get(key)
    const touch = (e: { c: Connection; idle: ReturnType<typeof setTimeout> | null }) => {
      if (e.idle) clearTimeout(e.idle)
      e.idle = setTimeout(() => { e.c.close(); this.couriers.delete(key) }, 60_000)
      return e.c
    }
    if (have && have.c.state === 'ready') return Promise.resolve(touch(have))
    have?.c.close()
    const c = new Connection({
      hostPort: host, keys: keyPairFromSeed(crypto.getRandomValues(new Uint8Array(32))), pins: this.pins, expectedFp: fp, courier: true, noReconnect: true,
      insecure: isLoopback(host) && typeof location !== 'undefined' && location.protocol === 'http:',
      ...(isTauri() ? { wsFactory: (u: string, f: string | undefined) => desktopWsFactory(u, f ?? fp) as unknown as WebSocket } : {}),
      solvePow: () => Promise.reject(new Error('couriers do not join')),
    })
    const e = { c, idle: null as ReturnType<typeof setTimeout> | null }
    this.couriers.set(key, e)
    return new Promise((res, rej) => {
      const t = setTimeout(() => { off(); rej(new Error('timeout')) }, 15_000)
      const off = c.onState((st) => {
        if (st.state === 'ready') { clearTimeout(t); off(); res(touch(e)) }
        else if (st.state === 'error' || st.state === 'closed' || st.state === 'fp_mismatch') { clearTimeout(t); off(); this.couriers.delete(key); rej(st.error ?? new Error(st.state)) }
      })
      c.connect()
    })
  }

  /** A friend link: anyone who opens it can send me one friend request (5 uses, 7 days). */
  createFriendLink(name: string) {
    return this.serial(async () => {
      const expires = Date.now() + 7 * 86400_000
      const boxes: Route[] = []
      for (const r of this.routes) {
        const s = this.servers.find((x) => x.hostPort === r.host && x.status === 'ready')
        if (!s) continue
        const tok = crypto.getRandomValues(new Uint8Array(32))
        try {
          const { id } = await s.conn.request<{ id: string }>('mailbox.open', { kind: 'request', token_hash: b64e(sha256(tok)), expires_at: expires, uses: 5 })
          boxes.push({ host: r.host, fp: r.fp, mailbox: id, token: b64e(tok) })
        } catch (e: any) { this.note('friend link on ' + r.host + ': ' + (e?.msg ?? e)) }
      }
      if (!boxes.length) throw new Error('None of your servers keeps DM mailboxes, so a friend link could not reach you.')
      this.linkBoxes = [...this.linkBoxes.filter((b) => b.expires > Date.now()), ...boxes.map((b) => ({ ...b, expires }))]
      await this.save()
      return encodeFriendLink({ a: this.me, n: name.slice(0, 64), r: boxes, x: expires })
    })
  }

  /** Send a friend request through someone's friend link (no shared server needed). */
  useFriendLink(link: string, myName: string) {
    return this.serial(async () => {
      const l = decodeFriendLink(link)
      if (l.a === this.me) throw new Error("That's your own link.")
      if (this.friends[l.a]?.state === 'friend') throw new Error('You are already friends.')
      if (l.x < Date.now()) throw new Error('This friend link has expired. Ask for a new one.')
      if (!this.routes.length) throw new Error('None of your servers keeps DM mailboxes yet, so they could not answer you.')
      let lastErr: any = null
      for (const r of l.r) {
        try {
          const c = await this.courier(r.host, r.fp)
          const k = await c.request<{ keys: { device: string; key: string }[]; card: DmCard }>('mailbox.keys.take', { mailbox_id: r.mailbox, token: r.token })
          if (!cardOk(k.card, l.a)) throw new Error("Their DM keys don't check out.")
          const boxes = await this.openBoxes()
          if (!boxes.length) throw new Error('Could not open a mailbox for them on your servers.')
          const p = makePayload(this.keys, { k: 'req', id: rid(), ts: Date.now(), name: myName.slice(0, 64), card: this.cardNow(), routes: boxes })
          const { outer, sessions } = this.sealRequest(k.card, k.keys, p)
          await c.request('mailbox.deposit', { mailbox_id: r.mailbox, token: r.token, msg_id: p.id, body: b64e(utf8ToBytes(JSON.stringify(outer))) })
          this.friends[l.a] = { account: l.a, name: l.n || l.a.slice(0, 12), state: 'outgoing', card: k.card, theirRoutes: [], myBoxes: boxes, since: Date.now(),
            via: 'a friend link', sessions, unread: 0, lastAt: Date.now() }
          await this.save()
          return l.n
        } catch (e: any) { lastErr = e; this.note('friend link via ' + r.host + ': ' + (e?.msg ?? e?.message ?? e)) }
      }
      throw new Error(lastErr?.msg ?? lastErr?.message ?? 'None of their servers answered.')
    })
  }

  setAllowRequests(on: boolean) {
    return this.serial(async () => {
      this.allowRequests = on
      if (!on) {
        for (const r of this.routes) {
          const s = this.servers.find((x) => x.hostPort === r.host)
          if (r.requestBox) await s?.conn.request('mailbox.close', { id: r.requestBox }).catch(() => {})
          r.requestBox = undefined
        }
      }
      await this.save()
    }).then(() => { if (on) return this.retrySetup() })
  }

  debug() {
    return { me: this.me.slice(0, 20), device: this.deviceId, routes: $state.snapshot(this.routes), outbox: this.outbox.length,
      friends: Object.values(this.friends).map((f) => ({ name: f.name, state: f.state, routes: f.theirRoutes.length, boxes: f.myBoxes.length })) }
  }
}

export { parseAccountToken }

/** Friend link: decibel://friend#<base64url JSON>. The part after # never reaches a server. */
export interface FriendLink { a: string; n: string; r: Route[]; x: number }

export function encodeFriendLink(l: FriendLink) {
  return 'decibel://friend#' + b64e(utf8ToBytes(JSON.stringify(l)))
}

export function isFriendLink(s: string) { return /^decibel:\/\/friend#/.test(s.trim()) }

export function decodeFriendLink(s: string): FriendLink {
  const m = /^decibel:\/\/friend#([A-Za-z0-9_-]+)$/.exec(s.trim())
  if (!m) throw new Error('That is not a Decibel friend link.')
  let l: FriendLink
  try { l = JSON.parse(new TextDecoder().decode(b64d(m[1]))) } catch { throw new Error('This friend link is damaged.') }
  try { parseAccountToken(l.a) } catch { throw new Error('This friend link is damaged.') }
  if (!Array.isArray(l.r) || !l.r.length || l.r.some((r) => !r.host || !r.fp || !r.mailbox || !r.token)) throw new Error('This friend link is damaged.')
  l.r = l.r.slice(0, 3)
  return l
}

/** host:port on this machine only (127.x, localhost, ::1). */
export function isLoopback(hostPort: string) {
  const h = hostPort.replace(/:\d+$/, '').replace(/^\[|\]$/g, '').toLowerCase()
  return h === 'localhost' || h === '::1' || /^127\./.test(h)
}
