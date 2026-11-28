// Decibel Effect Format (DEF) v1 validator, a 1:1 port of
// server/internal/profile/def.go + flash.go. Both must pass shared/vectors/def.json.

export type DEFLayer = Record<string, any> & { kind: string }
export interface DEF {
  v: 1
  duration_ms: number
  loop: boolean
  trigger: 'always' | 'hover' | 'open'
  layers: DEFLayer[]
}
export type DEFResult = { ok: true; def: DEF } | { ok: false; error: string; msg: string }

const rgbRE = /^#[0-9a-f]{6}$/
const rgbaRE = /^#[0-9a-f]{8}$/
export const hashRE = /^[0-9a-f]{64}$/

type FSpec =
  | { kind: 'int'; min: number; max: number }
  | { kind: 'enum'; values: string[] }
  | { kind: 'rgb' | 'hash' | 'shape' | 'stops' | 'colors' }

const int = (min: number, max: number): FSpec => ({ kind: 'int', min, max })
const enm = (...values: string[]): FSpec => ({ kind: 'enum', values })

export const KINDS: Record<string, Record<string, FSpec>> = {
  gradient: { stops: { kind: 'stops' }, angle: int(0, 359) },
  image: { asset: { kind: 'hash' }, x: int(0, 1000), y: int(0, 1000), w: int(0, 1000), h: int(0, 1000), opacity: int(0, 1000) },
  particles: {
    shape: { kind: 'shape' }, color: { kind: 'rgb' }, rate: int(1, 40), max: int(1, 60), life_ms: int(200, 5000),
    speed: int(0, 1000), gravity: int(-1000, 1000), area: enm('card', 'avatar', 'name'),
  },
  frame: { target: enm('avatar', 'card'), color: { kind: 'rgb' }, width: int(1, 12), style: enm('solid', 'double', 'glow') },
  name: { colors: { kind: 'colors' }, glow: int(0, 1000) },
}

export const KEY_FIELDS: Record<string, FSpec> = {
  at: int(0, 1000), opacity: int(0, 1000), x: int(-1000, 1000), y: int(-1000, 1000),
  scale: int(0, 4000), rotate: int(-3600, 3600), hue: int(0, 360),
}

class DefError extends Error {
  constructor(public code: string, msg: string) { super(msg) }
}
const fail = (code: string, msg: string): never => { throw new DefError(code, msg) }
const isObj = (v: unknown): v is Record<string, any> => typeof v === 'object' && v !== null && !Array.isArray(v)
const isInt = (v: unknown): v is number => typeof v === 'number' && Number.isInteger(v)

function checkField(name: string, f: FSpec, v: unknown) {
  switch (f.kind) {
    case 'int':
      if (!isInt(v) || v < f.min || v > f.max) fail('def_field', `${name} out of range`)
      return
    case 'enum':
      if (typeof v !== 'string' || !f.values.includes(v)) fail('def_field', `${name} invalid`)
      return
    case 'rgb':
      if (typeof v !== 'string' || !rgbRE.test(v)) fail('def_color', `${name} must be #rrggbb`)
      return
    case 'hash':
      if (typeof v !== 'string' || !hashRE.test(v)) fail('def_field', `${name} must be an asset hash`)
      return
    case 'shape':
      if (typeof v !== 'string' || !(v === 'dot' || v === 'spark' || v === 'star' || hashRE.test(v))) fail('def_field', 'shape invalid')
      return
    case 'stops':
      if (!Array.isArray(v) || v.length < 2 || v.length > 6) fail('def_field', 'gradient needs 2..6 stops')
      for (const s of v as unknown[]) {
        if (!isObj(s) || Object.keys(s).length !== 2) fail('def_field', 'stop must have color and at')
        const st = s as Record<string, unknown>
        if (typeof st.color !== 'string' || !rgbaRE.test(st.color)) fail('def_color', 'stop color must be #rrggbbaa')
        checkField('at', int(0, 1000), st.at)
      }
      return
    case 'colors':
      if (!Array.isArray(v) || v.length < 1 || v.length > 4) fail('def_field', 'name needs 1..4 colors')
      for (const c of v as unknown[]) if (typeof c !== 'string' || !rgbRE.test(c)) fail('def_color', 'colors must be #rrggbb')
      return
  }
}

function checkKeys(v: unknown) {
  if (!Array.isArray(v) || v.length < 1 || v.length > 12) fail('def_keys', 'keys must be a list of 1..12')
  let last = -1
  for (const k of v as unknown[]) {
    if (!isObj(k)) fail('def_keys', 'key must be an object')
    const key = k as Record<string, unknown>
    if (!('at' in key)) fail('def_keys', 'key needs at')
    for (const [name, val] of Object.entries(key)) {
      const f = KEY_FIELDS[name]
      if (!f) fail('def_field', `unknown key field ${name}`)
      checkField(name, f, val)
    }
    if ((key.at as number) < last) fail('def_keys', 'keys must be in time order')
    last = key.at as number
  }
}

export function validateDEF(input: unknown): DEFResult {
  try {
    if (!isObj(input)) fail('def_field', 'effect is not an object')
    const top = input as Record<string, any>
    if (top.v !== 1) fail('def_version', 'unsupported effect version')
    if (!isInt(top.duration_ms) || top.duration_ms < 400 || top.duration_ms > 20000) fail('def_duration', 'duration must be 400..20000 ms')
    if (!['always', 'hover', 'open'].includes(top.trigger)) fail('def_trigger', 'trigger must be always, hover or open')
    if (typeof top.loop !== 'boolean') fail('def_field', 'loop must be true or false')
    for (const k of Object.keys(top)) {
      if (!['v', 'duration_ms', 'trigger', 'loop', 'layers'].includes(k)) fail('def_field', `unknown field ${k}`)
    }
    if (!Array.isArray(top.layers) || top.layers.length < 1 || top.layers.length > 8) fail('def_layers', 'an effect has 1..8 layers')
    let keyed = 0
    for (const l of top.layers as unknown[]) {
      if (!isObj(l)) fail('def_kind', 'layer must be an object')
      const layer = l as Record<string, unknown>
      const spec = KINDS[layer.kind as string]
      if (typeof layer.kind !== 'string' || !spec) fail('def_kind', 'unknown layer kind')
      for (const [name, f] of Object.entries(spec)) {
        if (!(name in layer)) fail('def_field', `missing ${name}`)
        checkField(name, f, layer[name])
      }
      for (const [name, v] of Object.entries(layer)) {
        if (name in spec || name === 'kind') continue
        if (name === 'easing') { if (v !== 'linear' && v !== 'ease') fail('def_field', 'easing must be linear or ease') }
        else if (name === 'keys') { checkKeys(v); keyed++ }
        else fail('def_field', `unknown field ${name}`)
      }
    }
    if (keyed > 3) fail('def_keys', 'at most 3 layers may be animated')
    const def = top as DEF
    if (flashes(def)) fail('def_flash', 'this animation flashes too fast; slow it down')
    return { ok: true, def }
  } catch (e) {
    if (e instanceof DefError) return { ok: false, error: e.code, msg: e.message }
    throw e
  }
}

// ---- flash check (see flash.go for the rule) ----

type RGB = [number, number, number]
const FLASH_DELTA = 0.1

function parseHex(s: string): [RGB, number] {
  const p = (i: number) => parseInt(s.slice(i, i + 2), 16) / 255
  return [[p(1), p(3), p(5)], s.length === 9 ? p(7) : 1]
}
const lin = (c: number) => (c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4))
export const relLum = ([r, g, b]: RGB) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b)
const fmod = (a: number, b: number) => a % b // Go math.Mod semantics (sign of dividend)

export function hueRotate(c: RGB, deg: number): RGB {
  if (deg === 0) return c
  const [r, g, b] = c
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b)
  const l = (mx + mn) / 2
  if (mx === mn) return c
  const d = mx - mn
  const s = d / (1 - Math.abs(2 * l - 1))
  let h: number
  if (mx === r) h = fmod((g - b) / d, 6)
  else if (mx === g) h = (b - r) / d + 2
  else h = (r - g) / d + 4
  h = fmod(h * 60 + deg + 720, 360)
  const C = (1 - Math.abs(2 * l - 1)) * s
  const X = C * (1 - Math.abs(fmod(h / 60, 2) - 1))
  const m = l - C / 2
  let o: RGB
  if (h < 60) o = [C, X, 0]
  else if (h < 120) o = [X, C, 0]
  else if (h < 180) o = [0, C, X]
  else if (h < 240) o = [0, X, C]
  else if (h < 300) o = [X, 0, C]
  else o = [C, 0, X]
  return [o[0] + m, o[1] + m, o[2] + m]
}

function baseColor(l: DEFLayer): [RGB, number, number] {
  const mean = (cs: string[]): [RGB, number] => {
    let r = 0, g = 0, b = 0, a = 0
    for (const s of cs) { const [c, al] = parseHex(s); r += c[0]; g += c[1]; b += c[2]; a += al }
    const n = cs.length
    return [[r / n, g / n, b / n], a / n]
  }
  switch (l.kind) {
    case 'gradient': { const [c, a] = mean(l.stops.map((s: any) => s.color)); return [c, a, 1] }
    case 'image': return [[1, 1, 1], 1, l.opacity / 1000]
    case 'name': { const [c] = mean(l.colors); return [c, 1, 1] }
    default: { const [c, a] = parseHex(l.color); return [c, a, 1] }
  }
}

export function interp(keys: Record<string, number>[], prop: string, phase: number, ease: boolean): number | undefined {
  const pts = keys.filter((k) => prop in k)
  if (pts.length === 0) return undefined
  if (phase <= pts[0].at) return pts[0][prop]
  for (let i = 0; i + 1 < pts.length; i++) {
    const a = pts[i], b = pts[i + 1]
    if (phase <= b.at) {
      if (b.at === a.at) return b[prop]
      let f = (phase - a.at) / (b.at - a.at)
      if (ease) f = f * f * (3 - 2 * f)
      return a[prop] + (b[prop] - a[prop]) * f
    }
  }
  return pts[pts.length - 1][prop]
}

/** Share of the card still covered after x/y/scale keys (see flash.go). */
function coverage(keys: Record<string, number>[], phase: number, ease: boolean): number {
  const x = interp(keys, 'x', phase, ease) ?? 0
  const y = interp(keys, 'y', phase, ease) ?? 0
  const s = (interp(keys, 'scale', phase, ease) ?? 1000) / 1000
  const span = (c: number) => Math.max(0, Math.min(1, c + s / 2) - Math.max(0, c - s / 2))
  return span(0.5 + x / 1000) * span(0.5 + y / 1000)
}

function flashes(d: DEF): boolean {
  const dur = d.duration_ms
  const total = d.loop ? 2 * dur : dur
  const dt = 1000 / 60
  for (const l of d.layers) {
    if (!l.keys) continue
    const keys = l.keys as Record<string, number>[]
    const ease = l.easing === 'ease'
    const [c, alpha, baseOp] = baseColor(l)
    const times: number[] = []
    let ref = NaN, dir = 0
    for (let i = 0; i * dt <= total; i++) {
      const t = i * dt
      const phase = d.loop ? fmod(t, dur) / dur * 1000 : Math.min(t / dur, 1) * 1000
      const opK = interp(keys, 'opacity', phase, ease)
      const op = opK === undefined ? baseOp : opK / 1000
      const hue = interp(keys, 'hue', phase, ease) ?? 0
      const L = op * alpha * relLum(hueRotate(c, hue)) * coverage(keys, phase, ease)
      if (Number.isNaN(ref)) { ref = L; continue }
      const delta = L - ref
      if (dir >= 0 && delta <= -FLASH_DELTA) { dir = -1; ref = L; times.push(t) }
      else if (dir <= 0 && delta >= FLASH_DELTA) { dir = 1; ref = L; times.push(t) }
      else if ((dir > 0 && L > ref) || (dir < 0 && L < ref)) ref = L
    }
    for (let i = 0; i < times.length; i++) {
      let n = 0
      for (let j = i; j < times.length && times[j] - times[i] < 1000; j++) n++
      if (n > 2) return true
    }
  }
  return false
}

/** Deterministic JSON: object keys sorted, no whitespace, integers only. */
export function canonicalJSON(v: unknown): string {
  if (v === null || typeof v === 'boolean' || typeof v === 'string') return JSON.stringify(v)
  if (typeof v === 'number') {
    if (!Number.isSafeInteger(v)) throw new Error('canonicalJSON: only integers allowed')
    return String(v)
  }
  if (Array.isArray(v)) return '[' + v.map(canonicalJSON).join(',') + ']'
  if (typeof v === 'object') {
    const o = v as Record<string, unknown>
    return '{' + Object.keys(o).filter((k) => o[k] !== undefined).sort().map((k) => JSON.stringify(k) + ':' + canonicalJSON(o[k])).join(',') + '}'
  }
  throw new Error('canonicalJSON: unsupported value')
}
