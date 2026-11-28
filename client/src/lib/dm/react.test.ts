import { describe, expect, it } from 'vitest'
import { reactionOk, toggleReaction } from './dm.svelte'

describe('DM reactions', () => {
  it('adds and takes back one person per emoji', () => {
    let r = toggleReaction(undefined, '👍', 'a', true)
    r = toggleReaction(r, '👍', 'b', true)
    r = toggleReaction(r, '👍', 'a', true) // twice = still once
    expect(r).toEqual({ '👍': ['b', 'a'] })
    r = toggleReaction(r, '👍', 'a', false)
    r = toggleReaction(r, '👍', 'b', false)
    expect(r).toEqual({})
  })
  it('accepts short emoji only', () => {
    expect(reactionOk('👍🏽')).toBe(true)
    expect(reactionOk('')).toBe(false)
    expect(reactionOk('a b')).toBe(false)
    expect(reactionOk('x'.repeat(33))).toBe(false)
    expect(reactionOk(5)).toBe(false)
  })
})
