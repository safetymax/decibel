// "One profile, everywhere" (Self Expression Update): the account keeps a main profile; every
// server shows it, and any field can be overridden for one server. Edits publish to all servers.
// Images are stored on this device too (content hashes are the same on every server), so a
// server that doesn't have one yet gets it uploaded before the profile is published there.
import { sha256 } from '@noble/hashes/sha2.js'
import { bytesToHex } from '@noble/hashes/utils.js'
import type { KV } from '../idb'
import type { ServerState } from './server.svelte'
import { fieldsOf, profileImages, type ProfileFields } from './profiles'
import { canonicalJSON } from '../def/validate'

export type FieldKey = keyof ProfileFields
/** Fields that can differ per server (everything). */
export const FIELD_KEYS: FieldKey[] = ['name', 'pronouns', 'status', 'bio', 'accent', 'theme', 'avatar', 'banner', 'name_style', 'effect', 'tz', 'widgets', 'nameplate', 'decoration']

/** Comparable form: empty values dropped, so "" and undefined match. */
export function norm(f: Partial<ProfileFields>): string {
  const o: Record<string, unknown> = {}
  for (const k of FIELD_KEYS) {
    const v = (f as any)[k]
    if (v === undefined || v === null || v === '' || (Array.isArray(v) && !v.length)) continue
    o[k] = v
  }
  return canonicalJSON(o)
}

/** Main fields with one server's overrides on top. */
export function mergeProfile(main: ProfileFields, over: Partial<ProfileFields> | undefined): ProfileFields {
  return { ...main, ...(over ?? {}) } as ProfileFields
}

interface Stored { main: ProfileFields; overrides: Record<string, Partial<ProfileFields>> }

export class MyProfile {
  main = $state<ProfileFields | null>(null)
  overrides = $state<Record<string, Partial<ProfileFields>>>({})
  /** Last publish problem per server (shown in the studio). */
  errors = $state<Record<string, string>>({})
  log = $state<string[]>([])
  private accountId = ''
  private loaded: Promise<void> = Promise.resolve()

  constructor(private kv: KV) {}

  private note(s: string) { this.log = [...this.log.slice(-30), `${new Date().toLocaleTimeString()} ${s}`] }
  private key() { return 'myprofile:' + this.accountId }

  /** Switch to an account (loads its stored profile). */
  use(accountId: string) {
    if (accountId === this.accountId) return this.loaded
    this.accountId = accountId
    this.main = null
    this.overrides = {}
    this.loaded = this.kv.get<Stored>(this.key()).then((s) => {
      if (this.accountId !== accountId) return
      this.main = s?.main ?? null
      this.overrides = s?.overrides ?? {}
    })
    return this.loaded
  }

  private async persist() {
    if (!this.main) return
    await this.kv.set(this.key(), $state.snapshot({ main: this.main, overrides: this.overrides }) as Stored)
  }

  merged(host: string): ProfileFields | null {
    return this.main ? mergeProfile(this.main, this.overrides[host]) : null
  }

  /** Keep an image on this device and return its content hash (same hash on every server). */
  async addImage(file: Blob): Promise<string> {
    const bytes = new Uint8Array(await file.arrayBuffer())
    const hash = bytesToHex(sha256(bytes))
    await this.kv.set('pimg:' + hash, { type: file.type || 'image/png', bytes })
    return hash
  }

  /** An object URL for a stored image (studio previews), or null. */
  async imageUrl(hash: string): Promise<string | null> {
    const v = await this.kv.get<{ type: string; bytes: Uint8Array }>('pimg:' + hash)
    return v ? URL.createObjectURL(new Blob([v.bytes as BlobPart], { type: v.type })) : null
  }

  /** A server (re)connected: adopt its profile as the main one the first time, else publish if it differs. */
  async onWelcome(s: ServerState) {
    await this.loaded
    if (!this.main) {
      const p = s.profiles[s.token]
      if (!p) return // nothing yet: the first edit in the studio creates the main profile
      this.main = fieldsOf(p)
      for (const img of profileImages(this.main)) await this.keepFrom(s, img.hash)
      await this.persist()
      this.note('main profile taken from ' + s.hostPort)
      return
    }
    const cur = s.profiles[s.token]
    const want = this.merged(s.hostPort)!
    // A server whose profile differs only by its own older edits becomes an override the first
    // time we see it (keeps what the user set there before profiles were shared).
    if (cur && !this.seen(s.hostPort)) {
      const f = fieldsOf(cur)
      const over: Partial<ProfileFields> = {}
      for (const k of FIELD_KEYS) if (norm({ [k]: (f as any)[k] }) !== norm({ [k]: (this.main as any)[k] })) (over as any)[k] = (f as any)[k]
      if (Object.keys(over).length) this.overrides = { ...this.overrides, [s.hostPort]: over }
      this.markSeen(s.hostPort)
      await this.persist()
      for (const img of profileImages(f)) await this.keepFrom(s, img.hash)
      return
    }
    this.markSeen(s.hostPort)
    if (!cur || norm(fieldsOf(cur)) !== norm(want)) await this.publish(s)
  }

  private seenHosts = new Set<string>()
  private seen(host: string) { return this.seenHosts.has(host) || !!this.overrides[host] }
  private markSeen(host: string) { this.seenHosts.add(host); this.kv.set('myprofile-seen:' + this.accountId + ':' + host, 1) }
  async loadSeen(hosts: string[]) {
    for (const h of hosts) if (await this.kv.get('myprofile-seen:' + this.accountId + ':' + h)) this.seenHosts.add(h)
  }

  /** Copy an image from a server into local storage (when adopting an existing profile). */
  private async keepFrom(s: ServerState, hash: string) {
    if (await this.kv.get('pimg:' + hash)) return
    try {
      const r = await fetch(s.fileUrl(hash))
      if (r.ok) await this.kv.set('pimg:' + hash, { type: r.headers.get('content-type') ?? 'image/png', bytes: new Uint8Array(await r.arrayBuffer()) })
    } catch { /* stays remote-only: re-uploading to new servers will fail until it's picked again */ }
  }

  /** Upload missing images, then publish the merged profile to one server. */
  async publish(s: ServerState) {
    const f = this.merged(s.hostPort)
    if (!f || s.status !== 'ready') return
    try {
      const up = new Set((await this.kv.get<string[]>('pup:' + s.hostPort)) ?? [])
      for (const img of profileImages(f)) {
        if (up.has(img.hash)) continue
        const v = await this.kv.get<{ type: string; bytes: Uint8Array }>('pimg:' + img.hash)
        if (!v) continue // not on this device: hope the server has it
        const r = await s.upload(new Blob([v.bytes as BlobPart], { type: v.type }), img.kind, img.kind)
        if (r.hash !== img.hash) this.note(`hash mismatch on ${s.hostPort}`)
        up.add(img.hash)
      }
      await this.kv.set('pup:' + s.hostPort, [...up])
      await s.publishProfile(f)
      const { [s.hostPort]: _, ...rest } = this.errors
      this.errors = rest
      this.note('published to ' + s.hostPort)
    } catch (e: any) {
      const msg = e?.msg ?? e?.message ?? String(e)
      this.errors = { ...this.errors, [s.hostPort]: msg }
      this.note(`publish ${s.hostPort}: ${msg}`)
      // An old server that doesn't know the new fields: publish the classic ones.
      if (e?.code === 'bad_profile' && /unknown field/i.test(msg)) {
        const { pronouns: _p, theme: _t, name_style: _n, tz: _z, widgets: _w, nameplate: _np, decoration: _d, ...classic } = f
        await s.publishProfile(classic).then(() => this.note('published classic fields to ' + s.hostPort)).catch(() => {})
      }
    }
  }

  /** Save from the studio: main fields and/or one server's overrides, then publish everywhere affected. */
  async save(servers: ServerState[], main: ProfileFields, overrides: Record<string, Partial<ProfileFields>>) {
    this.main = main
    this.overrides = overrides
    await this.persist()
    for (const s of servers) if (s.status === 'ready') await this.publish(s)
  }

  debug() { return { account: this.accountId, hasMain: !!this.main, overrides: Object.keys(this.overrides), errors: this.errors, log: this.log.slice(-10) } }
}
