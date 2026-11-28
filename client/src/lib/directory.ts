// Community directories: lists of public servers that people run (Decibel ships none). Each entry is a
// listing signed by the server itself; we check the signature and that its key is the fingerprint in
// the join link, so a directory can't send people to a server other than the one that signed.
// Server side: server/internal/directory (same canonical form: key-sorted JSON without "sig").
import { ed25519 } from '@noble/curves/ed25519.js'
import { fingerprint } from './crypto/ident'
import { b64d } from './net/b64'

export interface Listing {
  v: number; name: string; about: string; tags: string[] | null; lang: string; members: number; online: number
  link: string; fingerprint: string; icon?: string; at: number; key: string; sig: string
}
export interface Directory { v: number; name: string; about: string; by: string; at: number; entries: Listing[] }

function sorted(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(sorted)
  if (v && typeof v === 'object') return Object.fromEntries(Object.keys(v).sort().map((k) => [k, sorted((v as any)[k])]))
  return v
}

/** The signed bytes: the listing without sig, keys sorted, no spaces. */
export function canonical(l: Listing): string {
  const { sig: _sig, ...rest } = l
  return JSON.stringify(sorted(rest))
}

/** Why a listing can't be trusted, or '' when it checks out. */
export function checkListing(l: Listing): string {
  try {
    if (!l || typeof l !== 'object' || typeof l.key !== 'string' || typeof l.sig !== 'string') return 'not a listing'
    const pub = b64d(l.key), sig = b64d(l.sig)
    if (pub.length !== 32) return 'no valid key'
    if (!ed25519.verify(sig, new TextEncoder().encode(canonical(l)), pub)) return "signature doesn't match"
    if (fingerprint(pub) !== l.fingerprint) return "key doesn't match its fingerprint"
    if (!String(l.link).includes('fp=' + l.fingerprint)) return 'link points at another fingerprint'
    return ''
  } catch { return 'unreadable' }
}

/** Members/online as people read them ("40+ members"); the server rounds them down. */
export function sizeText(l: Pick<Listing, 'members' | 'online'>): string {
  const m = l.members >= 10 ? `${l.members}+ members` : l.members === 1 ? '1 member' : `${l.members} members`
  const o = l.online >= 5 ? `${l.online}+ online` : `${l.online} online`
  return `${m} · ${o}`
}

/** A directory address as typed: adds https://, refuses other schemes. */
export function normalizeUrl(raw: string): string {
  let s = raw.trim()
  if (!s) throw new Error('Enter the address of a directory.')
  if (!/^[a-z]+:\/\//i.test(s)) s = 'https://' + s
  const u = new URL(s)
  if (u.protocol !== 'https:' && !(u.protocol === 'http:' && /^(127\.0\.0\.1|localhost)$/.test(u.hostname))) throw new Error('Directories load over https only.')
  return u.toString()
}

/** Fetches and checks a directory: entries that don't check out are left out (counted). */
export async function loadDirectory(url: string, f: typeof fetch = fetch): Promise<{ dir: Directory; entries: Listing[]; leftOut: number }> {
  let res: Response
  try { res = await f(url, { credentials: 'omit', referrerPolicy: 'no-referrer' }) } catch {
    throw new Error("Couldn't load it. The address may be wrong, offline, or not allow apps to read it (it needs CORS, GitHub Pages works).")
  }
  if (!res.ok) throw new Error(`The directory answered ${res.status}.`)
  let dir: Directory
  try { dir = await res.json() } catch { throw new Error("That address isn't a Decibel directory.") }
  if (!dir || dir.v !== 1 || !Array.isArray(dir.entries)) throw new Error("That address isn't a Decibel directory.")
  const seen = new Set<string>()
  const entries: Listing[] = []
  let leftOut = 0
  for (const l of dir.entries.slice(0, 1000)) {
    if (checkListing(l) || seen.has(l.fingerprint)) { leftOut++; continue }
    seen.add(l.fingerprint)
    entries.push(l)
  }
  return { dir, entries, leftOut }
}
