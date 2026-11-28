import { describe, expect, it } from 'vitest'
import { dirtySections, stable } from './dirty'

describe('dirtySections', () => {
  const saved = { server: { name: 'A', description: '' }, voice: { enabled: true, default_bitrate_kbps: 64 } }
  it('is empty when nothing changed, even with other key order', () => {
    expect(dirtySections({ voice: { default_bitrate_kbps: 64, enabled: true }, server: { description: '', name: 'A' } }, saved)).toEqual([])
  })
  it('names the changed sections', () => {
    expect(dirtySections({ ...saved, voice: { enabled: false, default_bitrate_kbps: 64 } }, saved)).toEqual(['voice'])
  })
  it('handles no data yet', () => {
    expect(dirtySections(null, saved)).toEqual([])
  })
  it('stable treats undefined like null', () => {
    expect(stable({ a: undefined })).toBe(stable({ a: null }))
  })
})
