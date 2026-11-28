import { initOverlay } from '../desktop/overlay.svelte'
import { channelTree } from '../channels'
import { Vault, type Account } from '../vault/vault'
import { idbStore } from '../vault/idb-store'
import { isTauri, onDeepLink, tauriStore } from '../vault/tauri-store'
import { Pins } from '../net/pins'
import { idbKV, type KV } from '../idb'
import { hostPort, parseInvite, type Invite } from '../net/invite'
import { moveTarget, moveNote } from '../move'
import { ServerState, setNotifyEveryone } from './server.svelte'
import { applyTheme, BUILTIN_THEMES, type Theme } from '../theme'
import { checkForUpdate, webBuildChanged, type UpdateInfo } from '../update'
import { activity } from '../activity.svelte'
import { voice, type VoiceSettings, type Participant } from '../voice/voice.svelte'
import { softCue, setSoundSet } from '../voice/sounds'
import { initDesktopVoice } from '../voice/native'
import { DmService, isFriendLink } from '../dm/dm.svelte'
import { focused, notify, notifyPrefs } from '../notify.svelte'
import { discordPresence } from '../discordpresence.svelte'
import { initTray } from '../desktop/tray.svelte'
import { CHANGELOG, toAnnounce, type Release } from '../changelog'
import type { SectionId } from '../settings-sections'
import { b64e } from '../net/b64'
import { sign } from '../crypto/keys'
import { accountToken } from '../crypto/ident'
import type { ProfileFields } from './profiles'
import { MyProfile } from './myprofile.svelte'

const REKEY_CTX = 'decibel-rekey-v1:'
const utf8ToBytes = (t: string) => new TextEncoder().encode(t)

export interface Settings { /** The moth mascot: auto (Rosie on dark, Dusk on light) | rosie | luna | dusk | mark | off. */ mascot?: string; /** Discord-style shortcuts (Ctrl+Shift+D deafens). */ discordKeys?: boolean; /** Seasonal touches on the moth (scarf in winter, ...). Off unless turned on. */ mothSeasons?: boolean; /** Desktop app icon variant (window/taskbar): dusk | coral | dawn | mono. */ appIcon?: string; /** Who is talking: 'wave' = waveform ring around the picture (default), 'ring' = steady ring. */ speakingStyle?: 'wave' | 'ring'; /** Number on the app icon (tray/taskbar). */ iconBadge?: 'mentions' | 'all' | 'off'; reduceMotion: boolean; showEffects: boolean; /** Others' name fonts/colors. */ showNameStyles?: boolean; compact: boolean; linkPreviews?: boolean; notifications?: boolean; closeToTray?: boolean; shareActivity?: boolean; activityServers?: string[] | null
  /** Show Decibel in the local Discord app (opt-in), with voice status, server names only if wanted. */
  /** YouTube links: play inside Decibel or open in the browser (default: here, browser on the Linux app). */
  youtube?: 'here' | 'browser'
  /** Apps (Watch Together) may play YouTube videos via youtube-nocookie.com (asked the first time). */
  appVideos?: boolean
  /** Your own volume for videos in apps (0-100, only on this device), and whether they're muted. */
  appVideoVolume?: number; appVideoMuted?: boolean
  /** Community directory addresses the user added (Home > Find communities); none by default. */
  directories?: string[]
  discordPresence?: boolean; discordShowVoice?: boolean; discordShowServer?: boolean
  /** Text size factor (0.9 to 1.25). */ textScale?: number
  /** Time format: follow the system, or force 12 h / 24 h. */ clock?: 'auto' | '12' | '24'
  notifyMentions?: boolean; notifyDMs?: boolean; notifyEvents?: boolean; /** Soft sound with each notification (default on). */ notifySound?: boolean
  /** Sound style for every cue (voice join/leave, mute, notifications): soft | wood | glass | warm. */ soundSet?: string
  /** First steps on Home: when the account was last backed up, tried voice once, checklist dismissed. */
  backedUp?: number
  triedVoice?: boolean
  hideChecklist?: boolean
  /** My status: '' online, 'idle' away, 'dnd' do not disturb (no pop-ups; others see it). */
  status?: '' | 'idle' | 'dnd'
  /** Notifications per channel ("host:channelId") or whole server ("host:*"): all, mentions (default), none. */
  chanNotify?: Record<string, NotifyLevel>
  /** @everyone / @here count as mentions (highlight, Home, notifications). Default on. */
  notifyEveryone?: boolean
  /** Let others see "… is typing". */ sendTyping?: boolean
  /** Big headings in the serif display font, or the same font as the text. */ headingFont?: 'serif' | 'plain'
  /** Start the desktop app when the computer starts (mirrors the OS setting). */ autostart?: boolean }

const prefersReduced = () => typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches

/** Top-level client state: the vault, joined servers of the active account, navigation and UI toggles. */
/** Message text for a pop-up: mentions and channel tags as names. */
function plainBody(s: ServerState, body: string) {
  return body.replace(/<@(db1-[a-z2-7]{52})>/g, (_: string, t: string) => '@' + s.displayName(t)).replace(/<#(\d{1,15})>/g, (_: string, id: string) => '#' + (s.channels.find((c) => c.id === Number(id))?.name ?? 'deleted-channel')).replace(/<@(everyone|here)>/g, '@$1')
}

export type NotifyLevel = 'all' | 'mentions' | 'none'

export class AppState {
  ready = $state(false)
  /** What start-up is waiting for (the boot screen shows it when start-up takes long). */
  bootStep = $state('starting')
  bootError = $state('')
  accounts = $state<Account[]>([])
  activeAccount = $state<Account | undefined>(undefined)
  servers = $state<ServerState[]>([])
  #activeHost = $state<string | null>(null)
  get activeHost() { return this.#activeHost }
  set activeHost(v: string | null) {
    if (v !== this.#activeHost && (this.#view === 'admin' || this.#view === 'profile') && !this.mayLeave()) return
    this.#activeHost = v
  }
  activeChannel = $state<Record<string, number>>({})
  settings = $state<Settings>({ reduceMotion: prefersReduced(), showEffects: true, compact: false })
  theme = $state<Theme>(BUILTIN_THEMES[0])
  pendingInvite = $state<Invite | null>(null)
  #view = $state<'home' | 'chat' | 'settings' | 'admin' | 'profile'>('home')
  get view() { return this.#view }
  set view(v: 'home' | 'chat' | 'settings' | 'admin' | 'profile') {
    if (v !== this.#view && !this.mayLeave()) return
    this.#view = v
  }
  /** Set by a settings page while it has unsaved changes: returns true when something is unsaved. */
  leaveGuard: (() => boolean) | null = null
  #refusedAt = 0
  /** Ask before leaving a page with unsaved changes. One answer covers the rest of the same click. */
  mayLeave() {
    if (!this.leaveGuard?.()) return true
    if (performance.now() - this.#refusedAt < 300) return false
    if (typeof confirm === 'function' && confirm('You have unsaved changes. Leave without saving?')) { this.leaveGuard = null; return true }
    this.#refusedAt = performance.now()
    return false
  }
  /** Which settings tab SettingsView opens on (Home's quick links set it). */
  settingsTab = $state<SectionId>('accounts')
  /** A big release to announce in the "What's new" window. */
  whatsNew = $state<Release | null>(null)
  /** Debug: makes the current view throw once (error screen check). */
  debugCrash = $state(false)
  debugOpen = $state(false)
  /** Desktop app: a newer signed build on the releases repo, and the version the user said "Later" to. */
  update = $state<UpdateInfo | null>(null)
  updateLater = $state<string | null>(null)
  /** Web client: the local client was rebuilt since this page loaded. */
  webUpdate = $state(false)
  joinOpen = $state(false)
  /** A friend link opened from outside (decibel://friend#...), shown on the Friends page. */
  pendingFriendLink = $state<string | null>(null)
  /** Right side panel in chat: member list, search results or pinned messages. */
  panel = $state<'members' | 'search' | 'pins' | 'thread' | 'voicechat' | null>('members')
  /** Window narrower than NARROW_PX: the member list hides itself until its button asks for it (membersNarrow). */
  narrow = $state(false)
  membersNarrow = $state(false)
  /** The member list is on screen (panel 'members', and wide enough or asked for). */
  get membersShown() { return this.panel === 'members' && (!this.narrow || this.membersNarrow) }
  /** The member list button: show or hide it, whatever the window width. */
  toggleMembers() {
    if (this.membersShown) { if (this.narrow) this.membersNarrow = false; else this.panel = null }
    else { this.panel = 'members'; if (this.narrow) this.membersNarrow = true }
  }
  /** The open thread (panel 'thread'): root message id on a server. */
  thread = $state<{ host: string; channel: number; root: number } | null>(null)
  openThread(s: ServerState, channel: number, root: number) {
    s.threadCh[root] = channel
    this.thread = { host: s.hostPort, channel, root }
    this.panel = 'thread'
    if (!s.messages[-root]) s.loadHistory(-root).catch(() => {})
  }
  searchText = $state('')
  /** A message to scroll to and highlight once it is rendered. */
  jumpTarget = $state<{ host: string; channel: number; id: number } | null>(null)
  vault!: Vault
  /** Friends and DMs of the active account (null until started). */
  dm = $state<DmService | null>(null)
  /** Home sub-view: overview, friends, or a DM conversation (friend account token). */
  homeView = $state<{ kind: 'overview' } | { kind: 'friends' } | { kind: 'dm'; friend: string } | { kind: 'setup'; section: SectionId } | { kind: 'mentions' } | { kind: 'saved' } | { kind: 'discord' } | { kind: 'directories' } | { kind: 'safety' }>({ kind: 'overview' })
  pins!: Pins
  private kv!: KV

  async init(vaultStore = isTauri() ? tauriStore() : idbStore()) {
    this.bootStep = 'opening the local storage'
    this.kv = idbKV('decibel-client')
    this.pins = new Pins(this.kv)
    this.bootStep = isTauri() ? 'reading your accounts (waiting for the system keychain)' : 'reading your accounts'
    this.vault = await Vault.open(vaultStore)
    this.vault.subscribe(() => {
      this.accounts = this.vault.accounts()
      this.activeAccount = this.vault.active
    })
    this.bootStep = 'loading your settings (local storage)'
    const s = await this.kv.get<Settings>('settings')
    if (s) this.settings = { ...this.settings, ...s }
    this.applySettings()
    voice.init(await this.kv.get<VoiceSettings>('voice'), (v) => this.kv.set('voice', v))
    // Remember the open channel per server across restarts.
    this.activeChannel = (await this.kv.get<Record<string, number>>('activeChannel')) ?? {}
    $effect.root(() => { $effect(() => { const snap = $state.snapshot(this.activeChannel); this.kv.set('activeChannel', snap) }) })
    this.bootStep = 'starting voice and the tray'
    initDesktopVoice()
    initTray()
    if (this.settings.appIcon && this.settings.appIcon !== 'dusk') (globalThis as any).__TAURI__?.core?.invoke('app_set_icon', { variant: this.settings.appIcon }).catch(() => {})
    initOverlay()
    discordPresence.init()
    activity.sync()
    // "What's new" once per big release. Someone who already had accounts counts as upgrading.
    let seen = await this.kv.get<string>('seenChangelog')
    if (!seen && this.vault.accounts().length) seen = '0.1.0'
    this.whatsNew = toAnnounce(seen)
    if (!this.whatsNew) this.kv.set('seenChangelog', CHANGELOG[0].version)
    const t = await this.kv.get<Theme>('theme')
    if (t) this.theme = t
    applyTheme(this.theme)
    this.bootStep = 'connecting to your servers'
    this.connectAll()
    const inv = new URLSearchParams(location.search).get('invite')
    if (inv) {
      try { this.pendingInvite = parseInvite(inv) } catch { /* ignore */ }
      history.replaceState(null, '', location.pathname)
    }
    onDeepLink((url) => {
      if (isFriendLink(url)) { this.pendingFriendLink = url; this.view = 'home'; this.homeView = { kind: 'friends' }; return }
      try { this.pendingInvite = parseInvite(url) } catch { /* ignore bad links */ }
    })
    this.ready = true
    this.pollUpdates()
  }

  /** Events I'm going to: a quiet reminder 10 minutes before they start (once per event). */
  private reminded = new Set<string>()
  private remindEvents() {
    const now = Date.now()
    for (const s of this.servers) {
      for (const e of s.events) {
        const key = s.hostPort + ':' + e.id
        if (this.reminded.has(key) || !e.going.includes(s.token)) continue
        const until = e.starts_at - now
        if (until <= 10 * 60_000 && until > -60_000) {
          this.reminded.add(key)
          if (this.wants('events')) {
            const mins = Math.max(0, Math.round(until / 60_000))
            notify(e.title, `${mins ? `Starts in ${mins} min` : 'Starting now'} on ${s.server.name}`, () => { this.activeHost = s.hostPort; this.view = 'chat' })
          }
        }
      }
    }
  }

  /** Check for updates at start, every 30 minutes and when the window comes back (at most every 10 minutes).
   *  Desktop: signed releases. Web client: a rebuilt local client (offers Reload). */
  private lastUpdateCheck = 0
  private pollUpdates() {
    setInterval(() => this.remindEvents(), 30_000)
    this.checkUpdate()
    setInterval(() => this.checkUpdate(), 30 * 60_000)
    addEventListener('focus', () => { if (Date.now() - this.lastUpdateCheck > 10 * 60_000) this.checkUpdate() })
  }

  async checkUpdate(): Promise<string> {
    this.lastUpdateCheck = Date.now()
    try {
      if (!isTauri()) {
        this.webUpdate = await webBuildChanged()
        return this.webUpdate ? 'A new version is installed: reload to use it.' : 'You have the newest version.'
      }
      this.update = await checkForUpdate()
      return this.update ? `Version ${this.update.version} is available.` : 'You have the newest version.'
    } catch (e) {
      return 'Could not check for updates: ' + String(e)
    }
  }

  /** Set one setting, save and apply. */
  set<K extends keyof Settings>(k: K, v: Settings[K]) { this.settings[k] = v; this.saveSettings() }

  saveSettings() {
    this.kv.set('settings', $state.snapshot(this.settings))
    this.applySettings()
    activity.sync()
  }

  setTheme(t: Theme) {
    this.theme = t
    applyTheme(t)
    this.kv.set('theme', $state.snapshot(t))
  }

  applySettings() {
    notifyPrefs.sound = () => this.settings.notifySound !== false
    setSoundSet(() => this.settings.soundSet ?? 'soft')
    setNotifyEveryone(() => this.settings.notifyEveryone !== false)
    const r = document.documentElement
    r.toggleAttribute('data-reduce-motion', this.settings.reduceMotion)
    r.toggleAttribute('data-compact', !!this.settings.compact)
    r.toggleAttribute('data-plain-headings', this.settings.headingFont === 'plain')
    const k = Math.min(1.25, Math.max(0.9, this.settings.textScale ?? 1))
    r.style.setProperty('--db-font-size', `${Math.round(15 * k * 10) / 10}px`)
    r.style.fontSize = `${Math.round(16 * k * 10) / 10}px`
  }

  /** Whether a kind of notification is on (master switch + per kind). */
  wants(kind: 'mentions' | 'dms' | 'events') {
    if (this.settings.notifications === false || this.settings.status === 'dnd') return false
    return (kind === 'mentions' ? this.settings.notifyMentions : kind === 'dms' ? this.settings.notifyDMs : this.settings.notifyEvents) !== false
  }

  get active(): ServerState | undefined { return this.servers.find((s) => s.hostPort === this.activeHost) }

  /** (Re)start friends + DMs for the active account. Olm loads lazily (WebAssembly). */
  private startDm() {
    this.dm?.stop()
    this.dm = null
    const acc = this.vault.active
    if (!acc) return
    const dm = new DmService(this.kv, acc.id, this.vault.accountSeed(acc.id), this.pins)
    this.dm = dm
    dm.onMessage = (f, p) => {
      const here = this.view === 'home' && this.homeView.kind === 'dm' && this.homeView.friend === f.account
      if (this.wants('dms') && !(focused() && here)) notify(f.name, p.text ?? '', () => { this.view = 'home'; this.homeView = { kind: 'dm', friend: f.account } })
    }
    dm.onGroupMessage = (g, from, p) => {
      const here = this.view === 'home' && this.homeView.kind === 'dm' && this.homeView.friend === 'g:' + g.id
      if (this.wants('dms') && !(focused() && here)) notify(`${from.name} in ${g.name}`, p.text ?? '', () => { this.view = 'home'; this.homeView = { kind: 'dm', friend: 'g:' + g.id } })
    }
    // Friends see my main profile in DMs (sent end-to-end encrypted, resent when it changes).
    dm.profileSource = async () => {
      this.myProfile ??= new MyProfile(this.kv)
      await this.myProfile.use(acc.id)
      const m = this.myProfile.main
      const name = m?.name || this.servers.find((s) => s.token === dm.token)?.profiles[dm.token]?.name || ''
      if (!name) return null
      const img = m?.avatar ? await this.kv.get<{ type: string; bytes: Uint8Array }>('pimg:' + m.avatar) : null
      return { name, pronouns: m?.pronouns, accent: m?.accent, avatar: img ? { mime: img.type, bytes: img.bytes } : undefined }
    }
    dm.start(this.servers).catch((e) => { dm.error = 'Direct messages could not start: ' + e })
  }

  /** A channel's notification level (its own setting, else the server's, else mentions). */
  notifyLevel(s: ServerState, channelId: number): NotifyLevel {
    const n = this.settings.chanNotify ?? {}
    return n[`${s.hostPort}:${channelId}`] ?? n[`${s.hostPort}:*`] ?? 'mentions'
  }
  setNotifyLevel(s: ServerState, channelId: number | '*', level: NotifyLevel | null) {
    const n = { ...(this.settings.chanNotify ?? {}) }
    const k = `${s.hostPort}:${channelId}`
    if (level === null) delete n[k]
    else n[k] = level
    this.set('chanNotify', n)
  }
  /** Set my status everywhere (and remember it for the next start). */
  setStatus(st: '' | 'idle' | 'dnd') {
    this.set('status', st)
    for (const s of this.servers) if (s.status === 'ready') s.conn.request('status.set', { status: st }).catch(() => {})
  }

  /** Notify about mentions and replies (only when you aren't looking at that channel). */
  private watchMentions(s: ServerState) {
    s.conn.on('welcome', () => { if (this.settings.status) s.conn.request('status.set', { status: this.settings.status }).catch(() => {}) })
    s.onOtherMessage = (m) => {
      if (this.notifyLevel(s, m.channel_id) !== 'all' || m.thread_id) return
      const here = this.view === 'chat' && this.activeHost === s.hostPort && this.activeChannel[s.hostPort] === m.channel_id
      if (!this.wants('mentions') || (focused() && here)) return
      const ch = s.channels.find((c) => c.id === m.channel_id)?.name ?? ''
      notify(`${m.webhook || s.displayName(m.author)} in #${ch} (${s.server.name})`, plainBody(s, m.body), () => this.openChannel(s, m.channel_id))
    }
    s.onMention = (m) => {
      const here = this.view === 'chat' && this.activeHost === s.hostPort && this.activeChannel[s.hostPort] === m.channel_id
      if (!this.wants('mentions') || (focused() && here) || this.notifyLevel(s, m.channel_id) === 'none') return
      const ch = s.channels.find((c) => c.id === m.channel_id)?.name ?? ''
      const text = plainBody(s, m.body)
      notify(`${s.displayName(m.author)} in #${ch} (${s.server.name})`, text, () => this.openChannel(s, m.channel_id))
    }
  }

  /** Keep per-channel read marks on this device, so unread survives restarts. */
  private trackReads(accountId: string, s: ServerState) {
    const key = `read:${accountId}:${s.hostPort}`
    let t: ReturnType<typeof setTimeout> | null = null
    this.kv.get<Record<number, number>>(key).then((m) => s.loadReadMarks(m), () => s.loadReadMarks(undefined))
    s.onReadMarks = (marks) => {
      if (t) clearTimeout(t)
      t = setTimeout(() => this.kv.set(key, { ...marks }), 500)
    }
  }

  /** Soft cues when someone joins or leaves the voice channel you are in. */
  private watchVoice(s: ServerState) {
    s.onVoiceChange = (ch: number, before: Set<string>, now: Participant[]) => {
      if (voice.server !== s || voice.channelId !== ch || !voice.settings.sounds || voice.status !== 'connected') return
      const me = s.you.token
      const after = new Set(now.map((p) => p.token))
      if ([...after].some((t) => t !== me && !before.has(t))) softCue('other_join', 0.04)
      else if ([...before].some((t) => t !== me && !after.has(t))) softCue('other_leave', 0.04)
    }
  }

  /** A quiet note at the top (server moves). */
  moveNotice = $state('')
  private moving = new Set<string>()
  /** The server announced a new address (decibel restore elsewhere + moved_to): try it with the SAME
   *  pinned fingerprint; switch the saved server only when it answers as the same server. */
  private async followMove(s: ServerState, raw: unknown) {
    const to = moveTarget(raw, s.hostPort)
    const acc = this.vault.active
    const m = acc?.servers.find((x) => x.hostPort === s.hostPort)
    if (!to || !acc || !m || this.moving.has(s.hostPort) || acc.servers.some((x) => x.hostPort === to)) return
    this.moving.add(s.hostPort)
    const name = s.server.name || s.hostPort
    const probe = new ServerState(to, m.fp, this.vault.keyFor(acc.id, m.fp, m.mode), this.pins, acc.id)
    try {
      const result = await new Promise<'moved' | 'mismatch' | 'unreachable'>((done) => {
        const t = setTimeout(() => done('unreachable'), 20000)
        const off = probe.conn.onState((e) => {
          if (e.state === 'ready') { clearTimeout(t); off(); done('moved') }
          else if (e.state === 'fp_mismatch') { clearTimeout(t); off(); done('mismatch') }
        })
        probe.start()
      })
      probe.stop()
      this.moveNotice = moveNote(name, to, result)
      if (result !== 'moved') return
      await this.vault.addServer(acc.id, { hostPort: to, fp: m.fp, mode: m.mode, name: m.name })
      await this.vault.removeServer(acc.id, s.hostPort)
      const wasActive = this.activeHost === s.hostPort
      this.connectAll()
      if (wasActive) this.activeHost = to
    } finally { this.moving.delete(s.hostPort) }
  }

  /** My profile across servers (main + per-server overrides). */
  myProfile!: MyProfile

  connectAll() {
    if (voice.status !== 'idle') voice.leave(true)
    for (const s of this.servers) s.stop()
    const acc = this.vault.active
    this.servers = []
    if (!acc) return
    this.myProfile ??= new MyProfile(this.kv)
    const ready = this.myProfile.use(acc.id).then(() => this.myProfile.loadSeen(acc.servers.map((m) => m.hostPort)))
    for (const m of acc.servers) {
      const s = new ServerState(m.hostPort, m.fp, this.vault.keyFor(acc.id, m.fp, m.mode), this.pins, acc.id)
      s.defaultName = acc.label
      this.watchVoice(s)
      this.trackReads(acc.id, s)
      this.watchMentions(s)
      s.conn.on('welcome', () => activity.resend(s))
      s.conn.on('welcome', (w: any) => this.followMove(s, w?.server?.moved_to))
      s.conn.on('server.update', (w: any) => this.followMove(s, w?.server?.moved_to))
      if (m.mode === 'persona') s.conn.on('welcome', () => this.dropPersona(s))
      else s.conn.on('welcome', () => { this.republishProfile(s); ready.then(() => this.myProfile.onWelcome(s)) })
      this.servers.push(s)
      s.start()
    }
    this.activeHost = this.servers[0]?.hostPort ?? null
    this.startDm()
    // Land on Home when this account has no servers yet, otherwise in chat.
    if (this.view === 'home' || this.view === 'chat') this.view = this.servers.length ? 'chat' : 'home'
  }

  /** Personas were removed (Max 2026-11-25): a membership that still uses a per-server persona key
   *  moves to the account's main identity (the server moves roles, messages and the rest), then
   *  the profile is signed again with the main key. Runs once per such server. */
  private migrating = new Set<string>()
  private async dropPersona(s: ServerState) {
    const acc = this.vault.active
    const m = acc?.servers.find((x) => x.hostPort === s.hostPort)
    if (!acc || m?.mode !== 'persona' || this.migrating.has(s.hostPort)) return
    this.migrating.add(s.hostPort)
    try {
      const main = this.vault.keyFor(acc.id, m.fp, 'main')
      const sig = b64e(sign(main, utf8ToBytes(REKEY_CTX + s.token)))
      const prof = s.profiles[s.token]
      try { await s.conn.request('member.rekey', { token: accountToken(main.pub), sig }) } catch (e: any) {
        if (e?.code !== 'exists') throw e // already a member with the main identity: just use that one
      }
      if (prof) await this.kv.set('rekeyProfile:' + s.hostPort, { name: prof.name, accent: prof.accent, bio: prof.bio, status: prof.status, avatar: prof.avatar, banner: prof.banner, effect: prof.effect ?? null })
      await this.vault.addServer(acc.id, { ...m, mode: 'main' })
      this.connectAll()
    } catch (e: any) {
      console.warn('persona migration failed', s.hostPort, e)
    } finally { this.migrating.delete(s.hostPort) }
  }

  /** After a persona migration: publish the remembered profile with the main key. */
  private async republishProfile(s: ServerState) {
    const f = await this.kv.get<ProfileFields>('rekeyProfile:' + s.hostPort)
    if (!f) return
    try { await s.publishProfile(f); await this.kv.del('rekeyProfile:' + s.hostPort) } catch (e) { console.warn('profile republish failed', e) }
  }

  closeWhatsNew() {
    this.whatsNew = null
    this.kv.set('seenChangelog', CHANGELOG[0].version)
  }

  /** Open a settings tab directly (used by Home's quick links). */
  openSettings(tab: AppState['settingsTab']) {
    this.settingsTab = tab
    this.view = 'settings'
  }

  /** Open the profile editor for one server. */
  openProfile(hostPort: string) {
    this.activeHost = hostPort
    this.view = 'profile'
  }

  /** Open a channel on a server (Home's catch-up list, search results). */
  openChannel(s: ServerState, channelId: number) {
    this.activeHost = s.hostPort
    this.activeChannel[s.hostPort] = channelId
    s.markRead(channelId)
    this.view = 'chat'
  }

  /** Alt+Up/Down: previous/next text channel in sidebar order; with Shift only unread ones. */
  stepChannel(dir: -1 | 1, unreadOnly = false) {
    const s = this.active
    if (!s || this.view !== 'chat') return
    const t = channelTree(s.channels)
    const order = [...t.loose, ...t.cats.flatMap((g) => g.items)].filter((c) => c.kind === 'text')
    if (!order.length) return
    const cur = order.findIndex((c) => c.id === this.activeChannel[s.hostPort])
    for (let i = 1; i <= order.length; i++) {
      const c = order[(cur + dir * i + order.length * 2) % order.length]
      if (!unreadOnly || s.unread[c.id]) { this.openChannel(s, c.id); return }
    }
  }

  /** Open a channel and scroll to one message (search results, pins). */
  async jumpTo(s: ServerState, channelId: number, id: number, threadId?: number) {
    this.openChannel(s, channelId)
    if (!s.messages[channelId]) await s.loadHistory(channelId).catch(() => {})
    // A reply inside a thread: show the thread's first message in the channel and the reply in the thread panel.
    const target = threadId ?? id
    await s.loadUntil(channelId, target).catch(() => false)
    this.jumpTarget = { host: s.hostPort, channel: channelId, id: target }
    if (threadId) {
      this.threadJump = id // set first: the panel then doesn't jump to its newest reply
      this.openThread(s, channelId, threadId)
      await s.loadUntil(-threadId, id).catch(() => false)
    }
  }
  /** A reply to highlight in the thread panel (search results inside threads). */
  threadJump = $state<number | null>(null)

  /** Where "Close" in settings/admin/profile goes: chat if a server is open, else Home. */
  closeView() { this.view = this.active ? 'chat' : 'home' }

  async switchAccount(id: string) {
    await this.vault.switchTo(id)
    if (this.view !== 'home') this.view = 'chat'
    this.connectAll()
  }

  async createAccount(label: string) {
    const a = await this.vault.create(label)
    await this.switchAccount(a.id)
    return a
  }

  /** Join flow: connect with join data; on success remember the server in the account.
   *  Joins always use the account's main identity (personas were removed; old persona memberships
   *  are migrated by dropPersona). `__decibelTestPersona` exists only so e2e can create an old one. */
  join(invite: Invite, accountId: string, extra: { password?: string; accept_rules?: boolean }): ServerState {
    const mode: 'main' | 'persona' = (globalThis as any).__decibelTestPersona ? 'persona' : 'main'
    const hp = hostPort(invite)
    const keys = this.vault.keyFor(accountId, invite.fp, mode)
    const s = new ServerState(hp, invite.fp, keys, this.pins, accountId)
    s.defaultName = this.vault.accounts().find((a) => a.id === accountId)?.label ?? ''
    this.watchVoice(s)
    this.trackReads(accountId, s)
    this.watchMentions(s)
    // A new server gets my main profile right away.
    s.conn.on('welcome', () => { this.myProfile ??= new MyProfile(this.kv); this.myProfile.use(accountId).then(() => this.myProfile.onWelcome(s)) })
    s.conn.on('welcome', (w: any) => this.followMove(s, w?.server?.moved_to))
    s.conn.on('server.update', (w: any) => this.followMove(s, w?.server?.moved_to))
    s.conn.onState(async (e) => {
      if (e.state === 'ready' && !this.vault.accounts().find((a) => a.id === accountId)?.servers.some((x) => x.hostPort === hp)) {
        await this.vault.addServer(accountId, { hostPort: hp, fp: invite.fp, mode, name: s.server.name })
        if (this.vault.activeId !== accountId) await this.vault.switchTo(accountId)
        this.servers = [...this.servers.filter((x) => x.hostPort !== hp), s]
        this.dm?.attach(this.servers)
        this.activeHost = hp
        this.view = 'chat'
        this.pendingInvite = null
      }
    })
    s.start({ invite: invite.code, setup_code: invite.setup, password: extra.password || undefined, accept_rules: extra.accept_rules })
    return s
  }

  async leave(s: ServerState) {
    if (voice.server === s) await voice.leave(true)
    s.stop()
    await this.vault.removeServer(s.accountId, s.hostPort)
    this.servers = this.servers.filter((x) => x !== s)
    this.activeHost = this.servers[0]?.hostPort ?? null
    if (!this.servers.length) this.view = 'home'
  }
}

export const app = new AppState()
/** Content Security Policy refusals seen in this window (desktop app; debug: window.decibel.debug.csp()). */
const cspViolations: { directive: string; blocked: string; at: number }[] = []
if (typeof document !== 'undefined') document.addEventListener('securitypolicyviolation', (e) => {
  if (cspViolations.length < 50) cspViolations.push({ directive: e.effectiveDirective, blocked: e.blockedURI, at: Date.now() })
  console.warn('CSP refused', e.effectiveDirective, e.blockedURI)
})
if (typeof window !== 'undefined') (window as any).decibel = { app, debug: { csp: () => cspViolations.slice(), sigs: () => Object.fromEntries(app.servers.map((s) => { const c: Record<string, number> = { dropped: s.sigDropped }; for (const v of Object.values(s.sigs)) c[v] = (c[v] ?? 0) + 1; return [s.hostPort, c] })), get servers() { return app.servers }, pins: () => app.pins, cue: (kind: string) => softCue(kind), crash: () => { app.debugCrash = true }, theme: (name: string) => { const t = BUILTIN_THEMES.find((x) => x.name === name); if (t) app.setTheme(t) } } }
