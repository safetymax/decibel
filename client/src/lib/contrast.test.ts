import { describe, expect, it } from 'vitest'
import { contrast, parseColor, readable } from './contrast.svelte'

describe('readable names', () => {
  it('keeps colors that already read well', () => {
    expect(readable('#7fd1ff', '#15131c')).toBe('#7fd1ff') // light blue on Dusk
  })
  it('darkens light colors on a light background to 4.5:1', () => {
    const r = readable('#7fd1ff', '#f2f0f8')
    expect(r).not.toBe('#7fd1ff')
    expect(contrast(parseColor(r)!, parseColor('#f2f0f8')!)).toBeGreaterThanOrEqual(4.5)
    const y = readable('#ffb86b', '#f2f0f8')
    expect(contrast(parseColor(y)!, parseColor('#f2f0f8')!)).toBeGreaterThanOrEqual(4.5)
  })
  it('lightens dark colors on a dark background', () => {
    const r = readable('#202040', '#15131c')
    expect(contrast(parseColor(r)!, parseColor('#15131c')!)).toBeGreaterThanOrEqual(4.5)
  })
  it('passes unknown formats through', () => {
    expect(readable('var(--x)', '#fff')).toBe('var(--x)')
    expect(parseColor('rgb(1, 2, 3)')).toEqual([1, 2, 3])
  })
})
