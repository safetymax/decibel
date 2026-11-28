import { describe, expect, it } from 'vitest'
import { mergeProfile, norm } from './myprofile.svelte'
import { buildProfile, readProfile, profileImages } from './profiles'
import { ed25519 } from '@noble/curves/ed25519.js'
import { accountToken } from '../crypto/ident'

describe('my profile', () => {
  it('merges per-server overrides over the main profile', () => {
    const main = { name: 'Max', accent: '#ff8f7e', pronouns: 'he/him' }
    expect(mergeProfile(main, { name: 'Maxi' })).toEqual({ name: 'Maxi', accent: '#ff8f7e', pronouns: 'he/him' })
    expect(mergeProfile(main, undefined)).toEqual(main)
  })
  it('compares profiles ignoring empty values', () => {
    expect(norm({ name: 'a', accent: '#000000', bio: '' })).toBe(norm({ name: 'a', accent: '#000000' }))
    expect(norm({ name: 'a', accent: '#000000', widgets: [] })).toBe(norm({ name: 'a', accent: '#000000', effect: null }))
    expect(norm({ name: 'a', accent: '#000000' })).not.toBe(norm({ name: 'b', accent: '#000000' }))
  })
  it('signs the new fields, drops empty widgets, and reads them back', () => {
    const seed = new Uint8Array(32).fill(3)
    const keys = { priv: seed, pub: ed25519.getPublicKey(seed) }
    const img = 'a'.repeat(64)
    const { doc, sig } = buildProfile(keys, 'FP', {
      name: 'Max', accent: '#ff8f7e', pronouns: 'he/him', theme: { top: '#000000', bottom: '#ffffff' },
      name_style: { font: 'pixel', colors: ['#ff0000'], glow: 200 }, tz: 'Europe/Berlin',
      widgets: [{ kind: 'games', items: [{ title: 'Valheim', note: '', image: img }, { title: '  ' }] }, { kind: 'links', items: [{ label: 'x', url: 'javascript:1' }] }, { kind: 'text', body: ' hi ' }],
    })
    const p = readProfile(accountToken(keys.pub), doc, sig, 'FP')!
    expect(p.name_style).toEqual({ font: 'pixel', colors: ['#ff0000'], glow: 200 })
    expect(p.widgets).toEqual([{ kind: 'games', items: [{ title: 'Valheim', image: img }] }, { kind: 'text', body: 'hi' }])
    expect(p.tz).toBe('Europe/Berlin')
    expect(profileImages(p as any).map((i) => i.hash)).toEqual([img])
    // A default name style isn't stored.
    const plain = buildProfile(keys, 'FP', { name: 'Max', accent: '#ff8f7e', name_style: { font: 'default' } })
    expect(JSON.parse(plain.doc).name_style).toBeUndefined()
  })
})
