import { describe, expect, it } from 'vitest'
import { SECTIONS, visibleSections, section } from './settings-sections'

const ids = (q: string, desktop = true) => visibleSections(q, desktop).map((s) => s.id)

describe('settings sections', () => {
  it('has unique ids and an intro for each', () => {
    expect(new Set(SECTIONS.map((s) => s.id)).size).toBe(SECTIONS.length)
    for (const s of SECTIONS) expect(s.intro.length).toBeGreaterThan(10)
  })
  it('hides desktop-only sections in the browser', () => {
    expect(ids('')).toContain('desktop')
    expect(ids('', false)).not.toContain('desktop')
  })
  it('finds sections by the words on their rows', () => {
    expect(ids('push to talk')).toEqual(['voice', 'keys'])
    expect(ids('Text Size')).toEqual(['appearance'])
    expect(ids('tray')).toEqual(['desktop'])
    expect(ids('friend requests')).toContain('privacy')
    expect(ids('nothing like this')).toEqual([])
  })
  it('falls back to the first section for unknown ids', () => {
    expect(section('nope' as any).id).toBe('profile')
  })
})
