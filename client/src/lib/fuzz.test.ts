// Fuzz: outside input (message text, other people's signed profiles) never crashes the app and never
// gets past the checks: links stay http(s)/mailto, colors stay #rrggbb, file ids stay 64-hex.
import { describe, expect, it } from 'vitest'
import { utf8ToBytes } from '@noble/hashes/utils.js'
import { parseMarkdown, type MdNode } from './markdown'
import { readProfile, PROFILE_CTX } from './state/profiles'
import { keyPairFromSeed, sign, concat } from './crypto/keys'
import { accountToken } from './crypto/ident'
import { b64e } from './net/b64'

let seed = 12345
const rnd = (n: number) => { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return seed % n }
const pick = <T>(a: T[]) => a[rnd(a.length)]
const BITS = ['*', '**', '`', '```', '||', '>', '\n', '<@everyone>', '<@db1-', '<#12>', ':moth-hi:', ':x:', 'http://a.b/', 'https://x.y/z?q=1)', 'javascript:alert(1)',
  'mailto:a@b', 'data:text/html,<script>', '<script>alert(1)</script>', '<img src=x onerror=alert(1)>', '‮', '\u0000', 'ü', ' ', 'a', '[x](javascript:y)', '](', '\\', '&lt;', '"', "'"]
const text = () => Array.from({ length: rnd(40) }, () => pick(BITS)).join('')

function walk(ns: MdNode[], f: (n: MdNode) => void) {
  for (const n of ns) { f(n); if ('children' in n) walk(n.children, f) }
}

describe('fuzz', () => {
  it('markdown: no crash, only safe links', () => {
    for (let i = 0; i < 20000; i++) {
      const t = text()
      const nodes = parseMarkdown(t, { emoji: new Set(['x']) })
      walk(nodes, (n) => {
        if (n.type === 'a') expect(n.href, t).toMatch(/^(https?:\/\/|mailto:)/)
      })
    }
  })

  it('profiles: whatever a member signs, the app reads it safely', () => {
    const k = keyPairFromSeed(new Uint8Array(32).fill(7))
    const tok = accountToken(k.pub)
    const VALS: unknown[] = [null, 1, -1, 1e308, '', 'x', '#ff0000', '#FF0000', 'url(https://t.example/p.png)', 'red;background:url(x)', [], {}, ['#ff0000', 'x'], 'a'.repeat(5000), true,
      { colors: 'ab' }, { colors: ['#ff0000', '#00ff00'] }, { font: 'serif' }, [{ kind: 'links', items: 'x' }], [{ kind: 'links', items: [{ url: 'javascript:x' }] }], 'b'.repeat(64), '0'.repeat(64)]
    const KEYS = ['name', 'accent', 'bio', 'status', 'avatar', 'banner', 'pronouns', 'theme', 'name_style', 'nameplate', 'decoration', 'tz', 'widgets', 'effect']
    for (let i = 0; i < 3000; i++) {
      const doc: Record<string, unknown> = { v: 1, server_fp: 'FP', updated_at: 1 }
      for (const key of KEYS) if (rnd(2)) doc[key] = pick(VALS)
      const s = JSON.stringify(doc)
      const sig = b64e(sign(k, concat(PROFILE_CTX, utf8ToBytes(s))))
      const p = readProfile(tok, s, sig, 'FP')
      if (!p) continue
      expect(typeof p.name).toBe('string')
      if (p.accent !== undefined) expect(p.accent).toMatch(/^#[0-9a-f]{6}$/i)
      for (const f of [p.avatar, p.banner]) if (f !== undefined) expect(f).toMatch(/^[0-9a-f]{64}$/)
      for (const c of [...(p.name_style?.colors ?? []), ...(p.decoration?.colors ?? []), ...(p.nameplate?.colors ?? [])]) expect(c).toMatch(/^#[0-9a-f]{6}$/)
      for (const w of p.widgets ?? []) for (const it of w.items ?? []) if (w.kind === 'links') expect(it.url).toMatch(/^https?:\/\//)
      if (p.theme) { expect(p.theme.top).toMatch(/^#[0-9a-f]{6}$/); expect(p.theme.bottom).toMatch(/^#[0-9a-f]{6}$/) }
    }
  })
})
