import { describe, it, expect } from 'vitest'
import { MOTH_REACTIONS, isMothReaction, reactionMoth, mothReactionSvg } from './mothreact'
import { reactionOk } from './dm/dm.svelte'

describe('moth reactions', () => {
  it('knows its tokens and nothing else', () => {
    expect(MOTH_REACTIONS.length).toBe(8)
    for (const r of MOTH_REACTIONS) { expect(isMothReaction(r.token)).toBe(true); expect(r.token).toMatch(/^:moth-[a-z]+:$/) }
    expect(isMothReaction(':moth-nope:')).toBe(false)
    expect(isMothReaction('🔥')).toBe(false)
  })
  it('fits through DM reaction checks (short, no spaces)', () => {
    for (const r of MOTH_REACTIONS) expect(reactionOk(r.token)).toBe(true)
  })
  it('uses the viewer mascot, but never none or Mark', () => {
    expect(reactionMoth('luna', false)).toBe('luna')
    expect(reactionMoth('off', false)).toBe('rosie')
    expect(reactionMoth('mark', true)).toBe('rosie')
    expect(reactionMoth(undefined, true)).toBe('dusk')
  })
  it('preserves the meaning of all eight Rosie reactions at chat size', () => {
    const drawings = MOTH_REACTIONS.map(({ token }) => mothReactionSvg(token, 20, 'rosie', false))
    expect(new Set(drawings).size).toBe(8)
  })
  it('draws an svg for tokens only', () => {
    expect(mothReactionSvg(':moth-hi:', 20, undefined, false)?.startsWith('<svg')).toBe(true)
    expect(mothReactionSvg(':pog:', 20, undefined, false)).toBeNull()
  })
})
