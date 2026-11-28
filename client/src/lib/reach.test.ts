import { describe, expect, it } from 'vitest'
import { reachLabel } from './reach'

describe('reachLabel', () => {
  it('maps every verdict to a plain word and a tone', () => {
    expect(reachLabel('yes')).toMatchObject({ word: 'Yes', tone: 'ok' })
    expect(reachLabel('probably')).toMatchObject({ word: 'Probably', tone: 'warn' })
    expect(reachLabel('no')).toMatchObject({ word: 'No', tone: 'bad' })
    expect(reachLabel('tailscale')).toMatchObject({ word: 'Through Tailscale', tone: 'ok' })
    expect(reachLabel('checking')).toMatchObject({ word: 'Checking…', tone: 'warn' })
    expect(reachLabel('something-new')).toMatchObject({ word: 'Unknown', tone: 'warn' })
  })
})

describe('reachLabel text', () => {
  it('says it in a sentence, without settings words', () => {
    for (const v of ['yes', 'probably', 'no', 'tailscale', 'checking', 'x']) {
      const t = reachLabel(v).text
      expect(t.length).toBeGreaterThan(5)
      expect(t).not.toMatch(/\[|port_mapping|public_host/)
    }
  })
})
