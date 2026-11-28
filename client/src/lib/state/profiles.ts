import { utf8ToBytes } from '@noble/hashes/utils.js'
import { parseAccountToken } from '../crypto/ident'
import { concat, verify } from '../crypto/keys'
import { b64d } from '../net/b64'
import { canonicalJSON, validateDEF, type DEF } from '../def/validate'
import { sign, type KeyPair } from '../crypto/keys'
import { b64e } from '../net/b64'

export const PROFILE_CTX = utf8ToBytes('decibel-profile-v1\x00')

export interface Profile {
  v: 1
  server_fp: string
  name: string
  bio?: string
  accent: string
  avatar?: string
  banner?: string
  status?: string
  effect?: DEF
  updated_at: number
  pronouns?: string
  theme?: ProfileTheme
  name_style?: NameStyle
  /** IANA time zone; present only when the member shares their local time. */
  tz?: string
  widgets?: Widget[]
  nameplate?: Nameplate
  decoration?: Decoration
  /** Run by a program (self-declared by the account; shown as a Bot tag). */
  bot?: boolean
}

/** Profiles 3: art behind the name in member lists (gradient or picture). */
export interface Nameplate { colors?: string[]; angle?: number; image?: string; opacity?: number }
/** A drawn frame around the avatar (`overlay` = old profiles only, ignored since 0.4.2). Spin = slow turn of the colors (12 s). */
export interface Decoration { style?: 'ring' | 'double' | 'glow' | 'dashed' | 'dots'; colors?: string[]; overlay?: string; spin?: boolean; /** A built-in moth on the picture's corner. */ moth?: 'rosie' | 'luna' | 'dusk' }

/** Self Expression Update (2026-11-25). Same limits as server/internal/profile. */
export interface ProfileTheme { top: string; bottom: string }
export type NameFont = 'default' | 'rounded' | 'serif' | 'mono' | 'hand' | 'pixel' | 'display'
export interface NameStyle { font?: NameFont; colors?: string[]; glow?: number }
export interface WidgetItem { title?: string; note?: string; image?: string; label?: string; url?: string }
export interface Widget { kind: 'games' | 'links' | 'text'; title?: string; body?: string; items?: WidgetItem[] }

export const NAME_FONTS: { id: NameFont; label: string; css: string }[] = [
  { id: 'default', label: 'Standard', css: 'var(--db-font)' },
  { id: 'rounded', label: 'Rounded', css: '"Fredoka Variable", "Fredoka", var(--db-font)' },
  { id: 'serif', label: 'Serif', css: '"Fraunces Variable", Georgia, serif' },
  { id: 'mono', label: 'Mono', css: 'var(--db-font-mono)' },
  { id: 'hand', label: 'Handwritten', css: '"Caveat Variable", "Caveat", cursive' },
  { id: 'pixel', label: 'Pixel', css: '"Silkscreen", monospace' },
  { id: 'display', label: 'Poster', css: '"Bebas Neue", Impact, sans-serif' },
]
const HEX = /^#[0-9a-f]{6}$/

/** Drop anything outside the limits (defense in depth: the server checks the same). */
export function sanitizeExtras(p: Profile): Profile {
  // Types and formats first: a dishonest server could pass on a user-signed document it should have refused.
  const any = p as unknown as Record<string, unknown>
  for (const k of ['name', 'bio', 'status', 'pronouns', 'tz', 'avatar', 'banner']) if (any[k] !== undefined && typeof any[k] !== 'string') delete any[k]
  if (typeof p.name !== 'string') p.name = ''
  if (p.name.length > 64) p.name = p.name.slice(0, 64)
  if (p.accent !== undefined && !/^#[0-9a-f]{6}$/i.test(String(p.accent))) delete (any as { accent?: unknown }).accent
  for (const k of ['avatar', 'banner'] as const) if (p[k] && !/^[0-9a-f]{64}$/.test(p[k]!)) delete p[k]
  for (const k of ['theme', 'name_style', 'nameplate', 'decoration']) if (any[k] !== undefined && (typeof any[k] !== 'object' || any[k] === null || Array.isArray(any[k]))) delete any[k]
  for (const o of [p.name_style, p.nameplate, p.decoration] as ({ colors?: unknown } | undefined)[]) if (o && o.colors !== undefined && !Array.isArray(o.colors)) delete o.colors
  if (p.widgets !== undefined && !Array.isArray(p.widgets)) delete p.widgets
  if (p.widgets) p.widgets = p.widgets.filter((w) => w && typeof w === 'object' && (w.items === undefined || Array.isArray(w.items)))
  if (p.pronouns && p.pronouns.length > 40) delete p.pronouns
  if (p.theme && !(HEX.test(p.theme.top) && HEX.test(p.theme.bottom))) delete p.theme
  if (p.name_style) {
    const n = p.name_style
    if ((n.font && !NAME_FONTS.some((f) => f.id === n.font)) || (n.colors && (n.colors.length > 4 || !n.colors.every((c) => HEX.test(c)))) || (n.glow !== undefined && !(n.glow >= 0 && n.glow <= 1000))) delete p.name_style
  }
  if (p.nameplate) {
    const n = p.nameplate
    if (!!n.colors?.length === !!n.image || (n.colors && (n.colors.length < 2 || n.colors.length > 4 || !n.colors.every((c) => HEX.test(c))))) delete p.nameplate
  }
  if (p.decoration) {
    const d = p.decoration
    if (d.moth && !['rosie', 'luna', 'dusk'].includes(d.moth)) delete d.moth
    if ((d.style && !['ring', 'double', 'glow', 'dashed', 'dots'].includes(d.style)) || (d.colors && (d.colors.length > 2 || !d.colors.every((c) => HEX.test(c))))) delete p.decoration
  }
  if (p.tz && !/^[A-Za-z][A-Za-z0-9_+\-]*(\/[A-Za-z0-9_+\-]+){0,2}$/.test(p.tz)) delete p.tz
  if (p.widgets) {
    p.widgets = p.widgets.filter((w) => ['games', 'links', 'text'].includes(w.kind)).slice(0, 8)
    for (const w of p.widgets) if (w.kind === 'links') w.items = (w.items ?? []).filter((i) => /^https?:\/\//.test(i.url ?? ''))
  }
  return p
}

/** Verify a signed profile text against the member token and server; returns null if anything is off. */
export function readProfile(token: string, doc: string | undefined, sigB64: string | undefined, serverFp: string): Profile | null {
  if (!doc || !sigB64) return null
  try {
    const pub = parseAccountToken(token)
    if (!verify(pub, concat(PROFILE_CTX, utf8ToBytes(doc)), b64d(sigB64))) return null
    const p = JSON.parse(doc) as Profile
    if (p.server_fp !== serverFp) return null
    if (p.effect && !validateDEF(p.effect).ok) delete p.effect
    return sanitizeExtras(p)
  } catch {
    return null
  }
}

export const shortToken = (t: string) => t.slice(4, 12)

export interface ProfileFields { name: string; accent: string; bio?: string; status?: string; avatar?: string; banner?: string; effect?: DEF | null
  pronouns?: string; theme?: ProfileTheme | null; name_style?: NameStyle | null; tz?: string; widgets?: Widget[]
  nameplate?: Nameplate | null; decoration?: Decoration | null }

/** The published fields of a profile (what an edit compares against). */
export function fieldsOf(p: Profile): ProfileFields {
  return { name: p.name, accent: p.accent, bio: p.bio, status: p.status, avatar: p.avatar, banner: p.banner, effect: p.effect ?? null,
    pronouns: p.pronouns, theme: p.theme ?? null, name_style: p.name_style ?? null, tz: p.tz, widgets: p.widgets,
    nameplate: p.nameplate ?? null, decoration: p.decoration ?? null }
}

/** Asset hashes a profile needs on a server (avatar, banner, game covers). */
export function profileImages(f: ProfileFields): { hash: string; kind: 'avatar' | 'banner' }[] {
  const out: { hash: string; kind: 'avatar' | 'banner' }[] = []
  if (f.avatar) out.push({ hash: f.avatar, kind: 'avatar' })
  if (f.banner) out.push({ hash: f.banner, kind: 'banner' })
  for (const w of f.widgets ?? []) for (const i of w.items ?? []) if (i.image) out.push({ hash: i.image, kind: 'banner' })
  if (f.nameplate?.image) out.push({ hash: f.nameplate.image, kind: 'banner' })
  return out
}

/** Build the signed profile text for one server. Empty optional fields are left out. */
export function buildProfile(keys: KeyPair, serverFp: string, f: ProfileFields, now = Date.now()): { doc: string; sig: string } {
  const o: Record<string, unknown> = { v: 1, server_fp: serverFp, name: f.name.trim(), accent: f.accent, updated_at: now }
  for (const k of ['bio', 'status', 'avatar', 'banner', 'pronouns', 'tz'] as const) if (f[k]) o[k] = f[k]
  if (f.effect) o.effect = f.effect
  if (f.theme) o.theme = f.theme
  if (f.name_style && (f.name_style.font && f.name_style.font !== 'default' || f.name_style.colors?.length || f.name_style.glow)) {
    const n: Record<string, unknown> = {}
    if (f.name_style.font && f.name_style.font !== 'default') n.font = f.name_style.font
    if (f.name_style.colors?.length) n.colors = f.name_style.colors
    if (f.name_style.glow) n.glow = f.name_style.glow
    o.name_style = n
  }
  if (f.nameplate && (f.nameplate.image || (f.nameplate.colors?.length ?? 0) >= 2)) {
    const n = f.nameplate
    o.nameplate = n.image ? { image: n.image, ...(n.opacity ? { opacity: n.opacity } : {}) } : { colors: n.colors, ...(n.angle ? { angle: n.angle } : {}), ...(n.opacity ? { opacity: n.opacity } : {}) }
  }
  if (f.decoration?.style || f.decoration?.moth) {
    const d = f.decoration
    o.decoration = { ...(d.style ? { style: d.style } : {}), ...(d.colors?.length && d.style ? { colors: d.colors } : {}), ...(d.spin && d.style ? { spin: true } : {}), ...(d.moth ? { moth: d.moth } : {}) }
  }
  const ws = (f.widgets ?? []).map(cleanWidget).filter((w): w is Widget => !!w)
  if (ws.length) o.widgets = ws
  const doc = canonicalJSON(o)
  return { doc, sig: b64e(sign(keys, concat(PROFILE_CTX, utf8ToBytes(doc)))) }
}

/** Drop empty entries and fields that don't belong to the widget's kind (the server rejects them). */
function cleanWidget(w: Widget): Widget | null {
  const t = w.title?.trim()
  if (w.kind === 'text') return w.body?.trim() ? { kind: 'text', ...(t ? { title: t } : {}), body: w.body.trim() } : null
  if (w.kind === 'games') {
    const items = (w.items ?? []).filter((i) => i.title?.trim()).map((i) => ({ title: i.title!.trim(), ...(i.note?.trim() ? { note: i.note.trim() } : {}), ...(i.image ? { image: i.image } : {}) }))
    return items.length ? { kind: 'games', ...(t ? { title: t } : {}), items } : null
  }
  const items = (w.items ?? []).filter((i) => i.label?.trim() && /^https?:\/\/\S+$/.test(i.url?.trim() ?? '')).map((i) => ({ label: i.label!.trim(), url: i.url!.trim() }))
  return items.length ? { kind: 'links', ...(t ? { title: t } : {}), items } : null
}
