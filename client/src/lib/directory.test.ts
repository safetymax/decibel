import { describe, expect, it } from 'vitest'
import vector from './testdata-listing.json'
import { canonical, checkListing, loadDirectory, normalizeUrl, sizeText, type Listing } from './directory'

const good = vector as Listing

describe('directory', () => {
  it('checks a listing signed by the Go server', () => {
    expect(checkListing(good)).toBe('')
    expect(canonical(good)).toContain('"name":"Friday \\"Club\\" <&> Ü"')
  })
  it('rejects changed listings and wrong links', () => {
    expect(checkListing({ ...good, members: 400 })).toBe("signature doesn't match")
    expect(checkListing({ ...good, fingerprint: 'AAAA' })).not.toBe('')
    expect(checkListing({} as Listing)).toBe('not a listing')
  })
  it('loads a directory, leaving out bad and duplicate entries', async () => {
    const body = { v: 1, name: 'Test', about: '', by: '', at: 1, entries: [good, good, { ...good, name: 'Other' }] }
    const f = (async () => new Response(JSON.stringify(body))) as unknown as typeof fetch
    const r = await loadDirectory('https://x/dir.json', f)
    expect(r.entries.length).toBe(1)
    expect(r.leftOut).toBe(2)
    const bad = (async () => new Response('nope')) as unknown as typeof fetch
    await expect(loadDirectory('https://x', bad)).rejects.toThrow(/isn't a Decibel directory/)
  })
  it('normalizes addresses and sizes', () => {
    expect(normalizeUrl('lists.example.org/dir.json')).toBe('https://lists.example.org/dir.json')
    expect(() => normalizeUrl('http://lists.example.org')).toThrow(/https only/)
    expect(sizeText({ members: 40, online: 5 })).toBe('40+ members · 5+ online')
    expect(sizeText({ members: 3, online: 1 })).toBe('3 members · 1 online')
  })
})
