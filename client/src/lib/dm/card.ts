// Signed documents for DMs: the public DM card (device keys) and every message payload are signed
// with the account key, so a mailbox host or a relay can't forge or alter them.
import { utf8ToBytes } from '@noble/hashes/utils.js'
import { accountToken, parseAccountToken } from '../crypto/ident'
import { sign, verify, type KeyPair } from '../crypto/keys'
import { b64d, b64e } from '../net/b64'

/** JSON with sorted keys, so both sides sign the same bytes. */
export function canonical(v: unknown): string {
  if (v === null || typeof v !== 'object') return JSON.stringify(v)
  if (Array.isArray(v)) return '[' + v.map(canonical).join(',') + ']'
  const o = v as Record<string, unknown>
  return '{' + Object.keys(o).filter((k) => o[k] !== undefined).sort().map((k) => JSON.stringify(k) + ':' + canonical(o[k])).join(',') + '}'
}

const CTX = 'decibel-dm-v1\x00'

export function signDoc<T extends object>(keys: KeyPair, doc: T): T & { sig: string } {
  const body = { ...doc, sig: undefined }
  return { ...doc, sig: b64e(sign(keys, utf8ToBytes(CTX + canonical(body)))) }
}

/** Check a document signed by the account `token`. */
export function verifyDoc(token: string, doc: { sig?: string } & object): boolean {
  if (!doc?.sig) return false
  try {
    const pub = parseAccountToken(token)
    return verify(pub, utf8ToBytes(CTX + canonical({ ...doc, sig: undefined })), b64d(doc.sig))
  } catch { return false }
}

/** One device of an account (its Olm identity keys). `at` = last time it published itself. */
export interface CardDevice { id: string; curve: string; ed: string; name?: string; at?: number }

/** Public DM card: which devices belong to an account, signed by the account key (multi-device:
 *  docs/superpowers/specs/2026-11-25-multi-device-design.md). v1 cards had one `device`. */
export type DmCard =
  | { v: 1; account: string; device: CardDevice; at: number; sig: string }
  | { v: 2; account: string; devices: CardDevice[]; revoked?: string[]; at: number; sig: string }

export const MAX_DEVICES = 8
/** Devices that haven't published themselves for this long drop out of the list. */
export const DEVICE_STALE_MS = 90 * 86400_000

export function makeCard(keys: KeyPair, devices: CardDevice[], revoked: string[] = []): DmCard {
  return signDoc(keys, { v: 2 as const, account: accountToken(keys.pub), devices: devices.slice(0, MAX_DEVICES), revoked: revoked.slice(-64), at: Date.now() })
}

/** The devices of a card (v1 = one). */
export function cardDevices(c: DmCard | null | undefined): CardDevice[] {
  if (!c) return []
  return c.v === 2 ? c.devices : [c.device]
}

export function cardOk(c: DmCard | null | undefined, account?: string): c is DmCard {
  if (!c || (account && c.account !== account)) return false
  const devs = c.v === 1 ? (c.device ? [c.device] : []) : c.v === 2 && Array.isArray(c.devices) ? c.devices : []
  return devs.length > 0 && devs.length <= MAX_DEVICES && devs.every((d) => !!d?.id && !!d.curve) && verifyDoc(c.account, c)
}

/** Merge my device into the newest list: keep live devices, drop stale and revoked ones. */
export function mergeDevices(current: DmCard | null | undefined, me: CardDevice, now = Date.now()): { devices: CardDevice[]; revoked: string[] } {
  const revoked = current?.v === 2 ? [...(current.revoked ?? [])] : []
  const out = new Map<string, CardDevice>()
  for (const d of cardDevices(current)) if (!revoked.includes(d.id) && (d.at ?? current!.at) > now - DEVICE_STALE_MS) out.set(d.id, d)
  out.set(me.id, { ...me, at: now })
  const list = [...out.values()].sort((a, b) => (b.at ?? 0) - (a.at ?? 0)).slice(0, MAX_DEVICES)
  return { devices: list, revoked }
}

/** The newer of two valid cards for the same account. */
export function newerCard(a: DmCard | null | undefined, b: DmCard | null | undefined): DmCard | null {
  if (!a) return b ?? null
  if (!b) return a
  return b.at > a.at ? b : a
}

/** Where to deliver to someone: a mailbox on a server, with the token they gave you. */
export interface Route { host: string; fp: string; mailbox: string; token: string }

/** What travels inside an encrypted DM. */
/** One member of a group DM: their DM card and the group mailbox routes (with tokens) they opened for it. */
export interface GroupMember { account: string; name: string; card: DmCard; routes: Route[] }

export interface Payload {
  k: 'req' | 'accept' | 'msg' | 'routes' | 'bye' | 'edit' | 'delete' | 'react' | 'profile' | 'devices'
    | 'sync' | 'sent' | 'read'
    | 'group' | 'gjoin' | 'gmsg' | 'gedit' | 'gdelete' | 'greact' | 'gleave'
  from: string
  id: string
  ts: number
  name?: string
  card?: DmCard
  routes?: Route[]
  text?: string
  reply_to?: string
  /** edit/delete: the id of the message (always one of the sender's own). */
  target?: string
  /** react: the emoji, and whether it is added (true) or taken back. */
  emoji?: string
  on?: boolean
  /** profile: what the friend sees of me in DMs (the picture travels as an encrypted attachment in `att`). */
  prof?: { pronouns?: string; accent?: string }
  /** Group DMs (M3b): the group id; for 'group' the signed membership (name, owner, version, members). */
  group?: string
  gname?: string
  owner?: string
  version?: number
  members?: GroupMember[]
  /** Multi-device sync between my own devices: 'sent' carries a payload I sent (`inner`, JSON) to
   *  conversation `conv`; 'sync' carries a snapshot of friends, groups and my self routes. */
  inner?: string
  conv?: string
  snapshot?: unknown
  /** Encrypted attachments (see attach.ts). */
  att?: import('./attach').AttachRef[]
  sig: string
}

export function makePayload(keys: KeyPair, p: Omit<Payload, 'from' | 'sig'>): Payload {
  return signDoc(keys, { ...p, from: accountToken(keys.pub) }) as Payload
}

export function payloadOk(p: Payload | null | undefined): p is Payload {
  return !!p && typeof p.from === 'string' && typeof p.id === 'string' && verifyDoc(p.from, p)
}
