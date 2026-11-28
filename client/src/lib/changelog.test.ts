import { CHANGELOG, describe, expect, it } from 'vitest'
import { CHANGELOG, cmpVersion, toAnnounce } from './changelog'

describe('changelog', () => {
  it('is newest first with unique versions', () => {
    for (let i = 1; i < CHANGELOG.length; i++) expect(cmpVersion(CHANGELOG[i - 1].version, CHANGELOG[i].version)).toBeGreaterThan(0)
  })
  it('announces a big release once, never on first run', () => {
    expect(toAnnounce(undefined)).toBeNull()
    const latestBig = CHANGELOG.find((r) => r.big)!.version
    expect(toAnnounce('0.1.2')?.version).toBe(latestBig)
    expect(toAnnounce(latestBig)).toBeNull()
    expect(cmpVersion('0.10.0', '0.9.9')).toBeGreaterThan(0)
  })
})
