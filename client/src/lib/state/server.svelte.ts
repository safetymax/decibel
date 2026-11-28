import type { Scheduled } from '../sendlater'
import { readable } from '../contrast.svelte'
import { massMention } from '../markdown'
import { Connection, type ConnState, type JoinRequest, type ProtoError } from '../net/conn'
import type { Pins } from '../net/pins'
import type { KeyPair } from '../crypto/keys'
import { solvePowInWorker } from '../crypto/pow-runner'
import { accountToken } from '../crypto/ident'
import { isTauri } from '../vault/tauri-store'
import { desktopPost, desktopWsFactory, netBase } from '../net/desktop'
import { mergeMessages, addPending, settlePending, failPending, settleEcho, type Message, type ServerEvent } from './messages'
import { buildProfile, readProfile, shortToken, type Profile, type ProfileFields } from './profiles'
import { has, P } from '../perm'
import { newNonce, serverBody, signFields, sigState, type SigState } from '../msgsig'
import type { Participant } from '../voice/voice.svelte'

export interface Channel { app?: string; id: number; kind: 'text' | 'category' | 'voice' | 'app' | (string & {}); name: string; topic: string; parent_id: number | null; position: number; slowmode_sec: number; user_limit?: number; bitrate_kbps?: number; /** voice: only speakers are heard */ stage?: boolean }
export interface Role { id: number; name: string; color: string; position: number; perms: string }
export interface Member { token: string; joined_at: number; owner: boolean; roles: number[]; timeout_until: number; profile?: string; profile_sig?: string }
export interface Emoji { name: string; hash: string }
export interface LinkPreview { url: string; site?: string; title?: string; description?: string; image?: string; video?: import('../youtube').Video }

const loopback = (h: string) => /^(127\.0\.0\.1|localhost|\[::1\])(:\d+)?$/.test(h)

/** Everything the UI knows about one joined server. */
const SEND_TIMEOUT_MS = 15_000

/** Where a message lives in `messages`: its channel, or -root for thread replies. */
export const listKey = (m: { channel_id: number; thread_id?: number }) => (m.thread_id ? -m.thread_id : m.channel_id)

/** Settings > Notifications: count @everyone / @here as mentions (stored with the app settings). */
let notifyEveryone = () => true
export function setNotifyEveryone(f: () => boolean) { notifyEveryone = f }

export class ServerState {
  status = $state<ConnState>('idle')
  error = $state<ProtoError | null>(null)
  mismatch = $state<{ pinned: string; got: string } | null>(null)
  powProgress = $state(0)
  server = $state<{ name: string; description: string; icon?: string; fingerprint: string; rules: string; limits: any; profiles: any }>({ name: '', description: '', fingerprint: '', rules: '', limits: {}, profiles: {} })
  channels = $state<Channel[]>([])
  perms = $state<Record<number, string>>({})
  roles = $state<Role[]>([])
  members = $state<Record<string, Member>>({})
  profiles = $state<Record<string, Profile | null>>({})
  online = $state<string[]>([])
  /** Thread root id -> its channel (threads are kept in messages[-rootId]). */
  threadCh = $state<Record<number, number>>({})
  /** idle / dnd per member (online members only; '' or missing = plain online). */
  statuses = $state<Record<string, string>>({})
  emoji = $state<Emoji[]>([])
  /** Soundboard: on when the host turned it on; the clips (checked WAV files). */
  soundboard = $state(false)
  sounds = $state<{ id: number; name: string; hash: string; duration_ms: number; created_by: string }[]>([])
  overrides = $state<{ channel_id: number; role_id: number; allow: string; deny: string }[]>([])
  you = $state<{ token: string; owner?: boolean; roles?: number[]; perms?: string }>({ token: '' })
  /** Owners only: things the server wants them to know (disk almost full, a backup failed). */
  ownerNotices = $state<{ id: string; level: string; text: string; where?: string; at: number }[]>([])
  messages = $state<Record<number, Message[]>>({})
  hasMore = $state<Record<number, boolean>>({})
  raid = $state(false)
  unread = $state<Record<number, boolean>>({})
  /** Scheduled events (soonest first; ended ones stay a few hours). */
  events = $state<ServerEvent[]>([])
  /** What members are playing (only those who share it), by token. */
  activities = $state<Record<string, import('../activity.svelte').GameActivity>>({})
  /** Moderators: how many reported messages wait for a look (Server settings > Reports). */
  reportsOpen = $state(0)
  /** Linked channels (channel id -> the other server's names); see ui/LinkSection.svelte. */
  links = $state<Record<number, { peer_name: string; peer_channel: string; muted?: boolean }>>({})
  async loadLinks() {
    try {
      const r = await this.conn.request<{ links: { channel_id: number; peer_name: string; peer_channel: string; muted?: boolean }[] }>('link.list', {})
      this.links = Object.fromEntries((r?.links ?? []).map((l) => [l.channel_id, { peer_name: l.peer_name, peer_channel: l.peer_channel, muted: !!l.muted }]))
    } catch { this.links = {} } // older servers don't know links
  }
  /** My messages waiting to be sent later (lib/sendlater.ts); scheduledNote = the last 'sent'/'not sent' news. */
  scheduled = $state<Scheduled[]>([])
  scheduledNote = $state('')
  /** Ids of messages I saved on this server (Home > Saved). */
  savedIds = $state<number[]>([])
  /** Last message id read per channel (kept on this device; set by the app). */
  readMarks: Record<number, number> = {}
  /** The read mark before a channel was opened (for the "New messages" divider); ChatView takes it. */
  dividerMark: Record<number, number> = {}
  private readLoaded = false
  private lastMsg: Record<string, number> | null = null

  /** Read marks loaded from this device (may arrive before or after the welcome). */
  loadReadMarks(m: Record<number, number> | undefined) {
    this.readMarks = { ...(m ?? {}) }
    this.readLoaded = true
    if (this.lastMsg) this.computeUnread()
  }

  /** Unread = the server's newest message is newer than what this device read.
   *  A server seen for the first time starts as read (no wall of unread channels). */
  private computeUnread() {
    const first = Object.keys(this.readMarks).length === 0
    for (const [ch, id] of Object.entries(this.lastMsg ?? {})) {
      const c = Number(ch)
      if (this.readMarks[c] === undefined) this.readMarks[c] = first ? id : 0
      if (id > this.readMarks[c]) this.unread[c] = true
    }
    if (first) this.onReadMarks?.(this.readMarks)
    this.restoreMentions()
  }

  private restoring = false
  /** Mentions that came while you were away (newer than this device's read mark), so Home shows
   *  them after a restart too. Servers without mentions.list are skipped quietly. */
  async restoreMentions() {
    if (this.restoring || !this.you?.token) return
    this.restoring = true
    try {
      const r = await this.conn.request<{ messages: Message[] }>('mentions.list', { everyone: notifyEveryone(), limit: 50 })
      const fresh = r.messages.filter((m) => m.id > (this.readMarks[m.channel_id] ?? 0) && !this.mentions.some((x) => x.id === m.id))
      if (fresh.length) this.mentions = [...this.mentions, ...fresh].sort((a, b) => a.id - b.id).slice(-50)
    } catch { /* older server */ } finally { this.restoring = false }
  }

  /** One page of the mentions inbox (Home > Mentions): read and unread, newest first. */
  async mentionsPage(beforeId = 0): Promise<{ messages: Message[]; more: boolean }> {
    return this.conn.request('mentions.list', { everyone: notifyEveryone(), before_id: beforeId, limit: 25 })
  }

  /** Called when read marks change, to persist them. */
  onReadMarks?: (marks: Record<number, number>) => void
  /** Messages this session that mention you or reply to you (newest last); Home shows them. */
  mentions = $state<Message[]>([])
  /** Channel id -> token -> until (ms): who is typing right now. */
  typing = $state<Record<number, Record<string, number>>>({})
  /** Voice channel id -> people in it. */
  voice = $state<Record<number, Participant[]>>({})
  /** The app running in each voice room (voice activities). */
  voiceApps = $state<Record<number, { app: string; name: string; by: string; started_at: number }>>({})
  voiceEnabled = $state(false)
  /** Screen sharing allowed on this server (and its cap in kbps). */
  screenShare = $state(false)
  screenMaxKbps = $state(8000)
  voiceDefaultKbps = 0
  /** This server keeps encrypted DM mailboxes for members. */
  dmMailboxes = $state(false)
  linkPreviews = $state(false)
  editHistory = $state(false)
  private previews = new Map<string, Promise<LinkPreview | null>>()
  readonly conn: Connection
  readonly token: string
  /** Used to publish a first profile on servers where this identity has none yet. */
  defaultName = ''

  constructor(public hostPort: string, public fp: string, public keys: KeyPair, pins: Pins, public accountId: string) {
    this.token = accountToken(keys.pub)
    // Name + icon from the last visit, so the server list looks right while offline or connecting.
    try { const c = JSON.parse(localStorage.getItem('srvinfo:' + hostPort) ?? 'null'); if (c?.name) { this.server.name = c.name; this.server.icon = c.icon || undefined } } catch { /* no storage */ }
    this.conn = new Connection({
      hostPort, keys, pins, expectedFp: fp,
      insecure: loopback(hostPort) && typeof location !== 'undefined' && location.protocol === 'http:',
      // Desktop app: Rust opens the socket and trusts the server by fingerprint (self-signed works).
      ...(isTauri() ? { wsFactory: (u: string, f: string | undefined) => desktopWsFactory(u, f ?? fp) as unknown as WebSocket } : {}),
      solvePow: (c, p, b, on) => solvePowInWorker(c, p, b, on),
    })
    this.conn.onState((e) => {
      this.status = e.state
      if (e.state === 'ready') queueMicrotask(() => { this.loadScheduled(); this.loadSaved().catch(() => {}) })
      this.error = e.error ?? null
      this.mismatch = this.conn.mismatch
      if (e.powProgress !== undefined) this.powProgress = e.powProgress
    })
    this.conn.on('welcome', (w) => this.applyWelcome(w))
    this.conn.on('state.refresh', (w) => this.applyWelcome(w))
    this.conn.on('msg.new', ({ message }) => {
      const k = listKey(message)
      const had = (this.messages[k] ?? []).some((m) => m.id === message.id)
      this.messages[k] = settleEcho(this.messages[k] ?? [], message, this.you.token)
      this.checkSigs([message])
      if (message.thread_id) {
        this.threadCh[message.thread_id] = message.channel_id
        // Bump the reply count on the root (shown under it in the channel).
        const root = this.messages[message.channel_id]?.find((m) => m.id === message.thread_id)
        if (root && !had) root.thread = { count: (root.thread?.count ?? 0) + 1, last_at: message.created_at }
      }
      if (this.typing[message.channel_id]?.[message.author]) delete this.typing[message.channel_id][message.author]
      if (message.author !== this.you.token) {
        if (!message.thread_id) this.unread[message.channel_id] = true
        if (this.isForMe(message)) { this.mentions = [...this.mentions.slice(-49), message]; this.onMention?.(message) }
        else this.onOtherMessage?.(message)
      }
    })
    this.conn.on('msg.edited', ({ message }) => this.addMessages(listKey(message), [message]))
    this.conn.on('msg.deleted', ({ id, channel_id }) => {
      for (const k of [channel_id, ...this.threadKeys(channel_id)]) {
        const list = this.messages[k]
        if (!list?.some((m) => m.id === id)) continue
        this.messages[k] = list.filter((m) => m.id !== id)
        if (k < 0) { const root = this.messages[channel_id]?.find((m) => m.id === -k); if (root?.thread) root.thread = { ...root.thread, count: Math.max(0, root.thread.count - 1) } }
      }
    })
    this.conn.on('poll.update', ({ channel_id, message_id, poll }) => {
      const m = this.messages[channel_id]?.find((x) => x.id === message_id)
      if (m) m.poll = poll
    })
    // Moved (imported) messages were given to a member, or back: rewrite the loaded ones.
    this.conn.on('imported.moved', ({ from, to }: { from: string; to: string }) => {
      for (const k of Object.keys(this.messages)) {
        const list = this.messages[k as any]
        if (list?.some((m) => m.author === from)) this.messages[k as any] = list.map((m) => (m.author === from && m.origin ? { ...m, author: to } : m))
      }
    })
    this.conn.on('reports.count', ({ open }: { open: number }) => { this.reportsOpen = open })
    this.conn.on('link.changed', () => { this.loadLinks() })
    this.conn.on('owner.notices', ({ notices }: { notices: ServerState['ownerNotices'] }) => { this.ownerNotices = notices ?? [] })
    this.conn.on('scheduled.done', ({ id, sent, reason }: { id: number; sent: boolean; reason: string }) => {
      this.scheduled = this.scheduled.filter((m) => m.id !== id)
      this.scheduledNote = sent ? '' : `A message you scheduled was not sent: ${reason}.`
    })
    this.conn.on('activity', ({ token, activity }) => {
      if (activity) this.activities[token] = activity; else delete this.activities[token]
    })
    this.conn.on('events.update', ({ events }) => { this.events = events ?? [] })
    this.conn.on('react.update', (r) => {
      const m = [r.channel_id, ...this.threadKeys(r.channel_id)].map((k) => this.messages[k]?.find((x) => x.id === r.message_id)).find(Boolean)
      if (!m) return
      const rest = m.reactions.filter((x) => x.emoji !== r.emoji)
      m.reactions = r.count > 0 ? [...rest, { emoji: r.emoji, count: r.count, tokens: r.tokens }] : rest
    })
    this.conn.on('members.update', (u) => {
      if (u.removed) {
        delete this.members[u.removed]
        this.online = this.online.filter((t) => t !== u.removed)
      }
      if (u.member) this.setMember(u.member)
      // made (or no longer) a co-owner: owner-only things follow right away
      if (u.member?.token === this.you.token && !!u.member.owner !== !!this.you.owner) {
        this.you = { ...this.you, owner: !!u.member.owner }
        if (u.member.owner) this.conn.request<{ notices: ServerState['ownerNotices'] }>('owner.notices', {}).then((r) => (this.ownerNotices = r?.notices ?? [])).catch(() => {})
        else this.ownerNotices = []
      }
    })
    this.conn.on('status', ({ token, status }) => {
      if (status) this.statuses = { ...this.statuses, [token]: status }
      else { const { [token]: _, ...rest } = this.statuses; this.statuses = rest }
    })
    this.conn.on('presence', ({ token, online }) => {
      this.online = online ? [...new Set([...this.online, token])] : this.online.filter((t) => t !== token)
    })
    this.conn.on('profile.update', ({ token, profile, sig }) => {
      const m = this.members[token]
      if (m) { m.profile = profile; m.profile_sig = sig }
      this.profiles[token] = readProfile(token, profile, sig, this.fp)
    })
    this.conn.on('typing', ({ channel_id, token }) => {
      if (token === this.you.token) return
      this.typing[channel_id] = { ...(this.typing[channel_id] ?? {}), [token]: Date.now() + 6000 }
    })
    this.conn.on('voice.update', ({ channel_id, participants, activity }) => {
      const before = new Set((this.voice[channel_id] ?? []).map((p) => p.token))
      this.voice[channel_id] = participants
      if (activity) this.voiceApps[channel_id] = activity
      else delete this.voiceApps[channel_id]
      this.onVoiceChange?.(channel_id, before, participants)
    })
    this.conn.on('voice.speaking', ({ channel_id, token, speaking }) => {
      const p = this.voice[channel_id]?.find((x) => x.token === token)
      if (p) p.speaking = speaking
    })
    this.conn.on('emoji.update', ({ emoji }) => { this.emoji = emoji })
    this.conn.on('sounds.update', ({ sounds }) => { this.sounds = sounds ?? [] })
    this.conn.on('server.update', (u) => {
      if (u.server) { this.server = u.server; this.rememberInfo() }
      if (u.raid !== undefined) this.raid = u.raid
    })
  }

  /** Set by the app: a new message mentions or replies to you (notifications). */
  onMention?: (m: Message) => void
  /** Every other new message from someone else (channels set to "All messages" notify). */
  onOtherMessage?: (m: Message) => void
  /** Set by the voice layer: someone joined or left a voice channel (for soft cues). */
  onVoiceChange?: (ch: number, before: Set<string>, now: Participant[]) => void

  /** A link preview fetched by the server (cached per session; null when there is nothing to show). */
  preview(url: string): Promise<LinkPreview | null> {
    if (!this.linkPreviews) return Promise.resolve(null)
    let p = this.previews.get(url)
    if (!p) {
      p = this.conn.request<{ preview: LinkPreview | null }>('link.preview', { url }).then((r) => r.preview, () => null)
      this.previews.set(url, p)
    }
    return p
  }

  /** Preview images go through the server, so the image host never sees your IP. */
  previewImage(url: string) {
    return `${this.baseUrl()}/api/preview/img?u=${encodeURIComponent(url)}&t=${encodeURIComponent(this.conn.sessionToken)}`
  }

  /** Mentions you, or replies to one of your messages. */
  isForMe(m: Message) {
    if (m.body.includes(`<@${this.you.token}>`)) return true
    if (massMention(m.body) && m.author !== this.you.token && notifyEveryone()) return true
    if (m.reply_to == null) return false
    return (this.messages[m.channel_id] ?? []).some((x) => x.id === m.reply_to && x.author === this.you.token)
  }

  /** You looked at a channel: its mentions are read. */
  markRead(ch: number) {
    this.unread[ch] = false
    // Mentions in this channel's threads count as read too (their ids can be newer than the channel's).
    const newest = [...(this.messages[ch] ?? []), ...this.mentions.filter((m) => m.channel_id === ch)].reduce((n, m) => (m.id > n ? m.id : n), 0)
    if (newest > (this.readMarks[ch] ?? 0)) {
      this.dividerMark[ch] ??= this.readMarks[ch] ?? 0
      this.readMarks[ch] = newest; this.onReadMarks?.(this.readMarks)
    }
    if (this.mentions.some((m) => m.channel_id === ch)) this.mentions = this.mentions.filter((m) => m.channel_id !== ch)
  }

  start(join?: JoinRequest) { this.conn.connect(join) }
  stop() { this.conn.close() }

  private setMember(m: Member) {
    this.members[m.token] = m
    this.profiles[m.token] = readProfile(m.token, m.profile, m.profile_sig, this.fp)
  }

  applyWelcome(w: any) {
    this.server = w.server
    this.rememberInfo()
    this.channels = w.channels
    this.perms = w.perms
    this.roles = w.roles
    this.emoji = w.emoji
    this.soundboard = !!w.soundboard
    this.sounds = w.sounds ?? []
    this.overrides = w.overrides ?? []
    this.raid = !!w.raid
    this.voice = w.voice ?? {}
    this.voiceApps = w.voice_activities ?? {}
    this.voiceEnabled = !!w.voice_enabled
    this.screenShare = !!w.screen_share
    this.screenMaxKbps = w.screen_max_kbps || 8000
    this.voiceDefaultKbps = w.voice_default_kbps ?? 0
    this.dmMailboxes = !!w.dm_mailboxes
    this.linkPreviews = !!w.link_previews
    this.editHistory = !!w.edit_history
    this.lastMsg = w.last_msg ?? {}
    this.events = w.events ?? []
    this.activities = w.activities ?? {}
    if (this.readLoaded) this.computeUnread()
    this.you = w.you
    this.ownerNotices = w.you?.notices ?? []
    if (this.readLoaded) this.restoreMentions()
    this.online = w.online
    this.statuses = w.statuses ?? {}
    // After the welcome is applied (permissions known): moderators get the open report count.
    this.loadLinks()
    setTimeout(() => { if (this.can(P.MANAGE_MESSAGES)) this.conn.request<{ open: number }>('reports.list', {}).then((r) => (this.reportsOpen = r.open)).catch(() => {}) }, 0)
    const ms: Record<string, Member> = {}
    const ps: Record<string, Profile | null> = {}
    for (const m of w.members as Member[]) {
      ms[m.token] = m
      ps[m.token] = readProfile(m.token, m.profile, m.profile_sig, this.fp)
    }
    this.members = ms
    this.profiles = ps
    if (!this.profiles[this.token] && this.defaultName) {
      const hue = (this.token.charCodeAt(4) * 31 + this.token.charCodeAt(5)) % 360
      this.publishProfile({ name: this.defaultName.slice(0, 32), accent: hslHex(hue, 45, 42) }).catch(() => {})
    }
    // Refresh loaded channels after reconnect (we may have missed messages).
    for (const id of Object.keys(this.messages)) this.loadHistory(Number(id), true)
  }

  private addMessages(ch: number, ms: Message[], live = false) {
    this.checkSigs(ms)
    this.messages[ch] = mergeMessages(this.messages[ch] ?? [], ms)
    if (live) this.unread[ch] = true
  }

  /** Load older pages until message id is loaded (or the start of the channel). Returns whether it was found. */
  async loadUntil(ch: number, id: number, maxPages = 40) {
    for (let i = 0; i < maxPages; i++) {
      if ((this.messages[ch] ?? []).some((m) => m.id === id)) return true
      if (this.messages[ch] && !this.hasMore[ch]) return false
      await this.loadHistory(ch)
    }
    return (this.messages[ch] ?? []).some((m) => m.id === id)
  }

  /** Message lists of the open threads in a channel (keys are -rootId). */
  private threadKeys(ch: number) { return Object.entries(this.threadCh).filter(([, c]) => c === ch).map(([root]) => -Number(root)) }

  /** ch < 0: the thread under message -ch (its channel must be known: threadCh). */
  async loadHistory(ch: number, latest = false) {
    const list = this.messages[ch] ?? []
    const before = latest || list.length === 0 ? 0 : list[0].id
    const where = ch < 0 ? { channel_id: this.threadCh[-ch], thread_id: -ch } : { channel_id: ch }
    if (ch < 0 && !where.channel_id) return
    const r = await this.conn.request<{ messages: Message[] }>('msg.history', { ...where, before_id: before, limit: 50 })
    if (!latest || list.length === 0) this.hasMore[ch] = r.messages.length === 50
    this.addMessages(ch, r.messages)
  }

  private nonceSeq = 0

  // ---- signed messages (lib/msgsig) ----
  /** What each loaded message shows about its signature (by id). */
  sigs = $state<Record<number, SigState>>({})
  /** Per member: when their first signed message here was written (later unsigned ones get a warning). Remembered. */
  signers: Record<string, number> = {}
  /** Debug: my signatures the server didn't keep (should stay 0). */
  sigDropped = 0
  private signersLoaded = false

  /** My signature for a new message, over the text as the server will store it. */
  signNew(ch: number, body: string, o: { thread?: number; replyTo?: number; hashes?: string[] } = {}): string {
    return signFields(this.keys, { fp: this.fp, channel: ch, thread: o.thread ?? 0, nonce: newNonce(), at: Date.now(), replyTo: o.replyTo ?? 0, hashes: o.hashes ?? [], body: serverBody(body, this.can(P.MENTION_EVERYONE, ch)) })
  }

  /** Edit my message, signed. */
  async editMessage(m: Message, body: string) {
    const sig = signFields(this.keys, { edit: true, fp: this.fp, channel: m.channel_id, thread: m.thread_id ?? 0, nonce: newNonce(), at: Date.now(), replyTo: m.reply_to ?? 0, hashes: m.attachments.map((a) => a.hash), body: serverBody(body, this.can(P.MENTION_EVERYONE, m.channel_id)) })
    const r = await this.conn.request<{ sig?: string }>('msg.edit', { id: m.id, body, sig })
    if (r?.sig === 'dropped') this.sigDropped++
  }

  private checkSigs(ms: Message[]) {
    if (!this.signersLoaded) {
      this.signersLoaded = true
      try { this.signers = JSON.parse(localStorage.getItem('signers:' + this.hostPort) ?? '{}') } catch { this.signers = {} }
    }
    let learned = false
    const st: Record<number, SigState> = {}
    for (const m of ms) {
      if (m.id < 0) continue
      const s = sigState(m, this.fp, 0) // 'ok' | 'bad' | 'none' here (unsigned needs the signer list)
      if (s === 'ok' && !(this.signers[m.author] <= m.created_at)) { this.signers[m.author] = m.created_at; learned = true }
      st[m.id] = s
    }
    for (const m of ms) if (st[m.id] === 'none') st[m.id] = sigState(m, this.fp, this.signers[m.author] ?? 0)
    if (learned) try { localStorage.setItem('signers:' + this.hostPort, JSON.stringify(this.signers)) } catch { /* no storage */ }
    Object.assign(this.sigs, st)
  }

  /** Optimistic send: the message shows at once as pending, then is replaced by the server copy or marked failed.
   *  Rate-limit errors are rethrown so the composer can show the wait. */
  /** Load my waiting messages (older servers don't know scheduled.list: then it stays empty). */
  async loadScheduled() {
    try { const r = await this.conn.request<{ scheduled?: Scheduled[] }>('scheduled.list'); this.scheduled = r?.scheduled ?? [] } catch { this.scheduled = [] }
  }
  async schedule(ch: number, body: string, at: number, thread?: number) {
    const r = await this.conn.request<{ scheduled: Scheduled[] }>('scheduled.create', { channel_id: ch, body, send_at: at, ...(thread ? { thread_id: thread } : {}), sig: this.signNew(ch, body, { thread }) })
    this.scheduled = r.scheduled ?? []
  }
  /** My saved messages here (older servers: throws, the list says it may need an update). */
  async loadSaved(): Promise<Message[]> {
    const r = await this.conn.request<{ messages?: Message[] }>('saved.list')
    const list = r?.messages ?? []
    this.savedIds = list.map((m) => m.id)
    return list
  }
  async toggleSaved(id: number, on: boolean) {
    await this.conn.request('saved.toggle', { message_id: id, on })
    this.savedIds = on ? [...this.savedIds.filter((x) => x !== id), id] : this.savedIds.filter((x) => x !== id)
  }
  async unschedule(id: number) {
    try { const r = await this.conn.request<{ scheduled: Scheduled[] }>('scheduled.cancel', { id }); this.scheduled = r.scheduled ?? [] }
    catch { this.scheduled = this.scheduled.filter((m) => m.id !== id) }
  }

  async send(ch: number, body: string, attachments: { hash: string; name: string; kind?: string }[] = [], replyTo?: number, retryNonce?: string, thread?: number) {
    const nonce = retryNonce ?? `n${Date.now().toString(36)}-${++this.nonceSeq}`
    const k = thread ? -thread : ch
    if (thread) this.threadCh[thread] = ch
    const list = (this.messages[k] ?? []).filter((m) => m.nonce !== nonce)
    this.messages[k] = addPending(list, {
      id: -(++this.nonceSeq), channel_id: ch, author: this.you.token, body, reply_to: replyTo ?? null, created_at: Date.now(), edited_at: 0,
      attachments: attachments.map((a) => ({ ...a, mime: '', size: 0 })), reactions: [], pending: 'sending', nonce, ...(thread ? { thread_id: thread } : {}),
    })
    try {
      const r = await Promise.race([
        this.conn.request<{ message: Message; sig?: string }>('msg.send', { channel_id: ch, body, attachments, reply_to: replyTo, ...(thread ? { thread_id: thread } : {}),
          sig: this.signNew(ch, body, { thread, replyTo, hashes: attachments.map((a) => a.hash) }) }).then((r) => { if (r.sig === 'dropped') this.sigDropped++; return r }),
        new Promise<never>((_, rej) => setTimeout(() => rej({ code: 'timeout', msg: 'The server did not answer in time.' }), SEND_TIMEOUT_MS)),
      ])
      this.messages[k] = settlePending(this.messages[k] ?? [], nonce, r.message)
    } catch (e: any) {
      if (e?.retry_ms && !retryNonce) {
        // Rate limited: nothing was sent; drop the pending copy and let the composer keep the text.
        this.messages[k] = (this.messages[k] ?? []).filter((m) => m.nonce !== nonce)
      } else {
        this.messages[k] = failPending(this.messages[k] ?? [], nonce, e?.code === 'automod' ? e.msg : undefined, e?.code)
      }
      throw e
    }
  }

  retry(m: Message) {
    if (!m.nonce) return
    this.send(m.channel_id, m.body, m.attachments.map((a) => ({ hash: a.hash, name: a.name })), m.reply_to ?? undefined, m.nonce, m.thread_id).catch(() => {})
  }

  discard(m: Message) {
    const k = listKey(m)
    this.messages[k] = (this.messages[k] ?? []).filter((x) => x.nonce !== m.nonce || !m.nonce)
  }

  async publishProfile(f: ProfileFields) {
    const prev = this.profiles[this.token]?.updated_at ?? 0
    const { doc, sig } = buildProfile(this.keys, this.fp, f, Math.max(Date.now(), prev + 1))
    await this.conn.request('profile.set', { doc, sig })
    this.profiles[this.token] = readProfile(this.token, doc, sig, this.fp)
    const m = this.members[this.token]
    if (m) { m.profile = doc; m.profile_sig = sig }
  }

  baseUrl() {
    if (isTauri() && !this.conn['o'].insecure) return netBase(this.hostPort, this.conn['o'].expectedFp ?? this.fp)
    return `${this.conn['o'].insecure ? 'http' : 'https'}://${this.hostPort}`
  }
  /** still: first frame of an animated GIF (reduce motion). */
  private rememberInfo() { try { localStorage.setItem('srvinfo:' + this.hostPort, JSON.stringify({ name: this.server.name, icon: this.server.icon ?? '' })) } catch { /* no storage */ } }
  /** The server's icon (null = show initials). */
  iconUrl(still = false) { return this.server.icon ? this.fileUrl(this.server.icon, still) : null }
  /** A file's address on this server; anything but a 64-hex content hash gives an empty picture. */
  fileUrl(hash: string, still = false) { return /^[0-9a-f]{64}$/i.test(hash) ? `${this.baseUrl()}/f/${hash}${still ? '?still=1' : ''}` : 'data:,' }
  /** Desktop app: save a file to Downloads through the Rust side (returns the path). Null elsewhere. */
  async saveFile(hash: string, name: string): Promise<string | null> {
    if (!isTauri() || this.conn['o'].insecure) return null
    return (globalThis as any).__TAURI__.core.invoke('net_download', { hostPort: this.hostPort, fp: this.conn['o'].expectedFp ?? this.fp, hash, name })
  }

  async upload(file: Blob, kind: 'file' | 'avatar' | 'icon' | 'banner' | 'emoji' | 'effect' | 'sound' = 'file', name = 'file') {
    const fd = new FormData()
    fd.append('file', file, name)
    const auth = 'Bearer ' + this.conn.sessionToken
    const path = `/api/upload?kind=${kind}`
    if (isTauri() && !this.conn['o'].insecure) {
      // Webviews drop file bodies sent to the dbnet:// scheme: send the bytes through IPC instead.
      const r = await desktopPost(this.hostPort, this.conn['o'].expectedFp ?? this.fp, path, auth, fd)
      if (!r.ok) throw r.json as ProtoError
      return r.json as { hash: string; size: number; mime: string }
    }
    const res = await fetch(`${this.baseUrl()}${path}`, { method: 'POST', headers: { Authorization: auth }, body: fd })
    const j = await res.json()
    if (!res.ok) throw j as ProtoError
    return j as { hash: string; size: number; mime: string }
  }

  /** A message's writer: the webhook or imported name when there is one, else the member's name. */
  authorName(m: { author: string; webhook?: string; origin?: string }) {
    return this.isStandIn(m) ? m.webhook! : this.displayName(m.author)
  }

  /** Shown under a name that isn't a member: webhooks, and moved messages nobody has claimed yet. */
  isStandIn(m: { author: string; webhook?: string; origin?: string }) {
    return !!m.webhook && !(m.origin && this.members[m.author])
  }

  displayName(token: string) {
    return this.profiles[token]?.name ?? shortToken(token)
  }

  roleColor(token: string) {
    const m = this.members[token]
    if (!m) return ''
    const top = this.roles.filter((r) => m.roles.includes(r.id) && r.color).sort((a, b) => b.position - a.position)[0]
    return top?.color ? readable(top.color) : ''
  }

  can(bit: bigint, channelId?: number) {
    if (this.you.owner) return true
    return has(channelId ? this.perms[channelId] : this.you.perms, bit)
  }

  isTimedOut() { const m = this.members[this.you.token]; return !!m && m.timeout_until > Date.now() }
  get canModerate() { return this.can(P.KICK) || this.can(P.BAN) || this.can(P.TIMEOUT) }
  get canAdmin() { return this.can(P.MANAGE_SERVER) || this.can(P.MANAGE_CHANNELS) || this.can(P.MANAGE_ROLES) || this.can(P.VIEW_AUDIT) || this.can(P.BAN) || this.can(P.MANAGE_MESSAGES) }
}

function hslHex(h: number, s: number, l: number) {
  s /= 100; l /= 100
  const f = (n: number) => { const k = (n + h / 30) % 12; const c = l - s * Math.min(l, 1 - l) * Math.max(-1, Math.min(k - 3, 9 - k, 1)); return Math.round(c * 255).toString(16).padStart(2, '0') }
  return `#${f(0)}${f(8)}${f(4)}`
}
