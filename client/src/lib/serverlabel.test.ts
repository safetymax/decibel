import { describe, expect, it } from 'vitest'
import { labelLines, soundsOfficial } from './serverlabel'

describe('server label', () => {
  it('says hosts can change messages', () => {
    expect(labelLines({ upload_max_mb: 10 })[0].text).toMatch(/could change them/)
  })
  it('spots names that sound official', () => {
    for (const n of ['Decibel Support', 'OFFICIAL help', 'Ｄｅｃｉｂｅｌ', 'Staff room', 'Verified traders']) expect(soundsOfficial(n), n).toBe(true)
    for (const n of ['Friday Club', 'Max & friends']) expect(soundsOfficial(n), n).toBe(false)
  })
})
