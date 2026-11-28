import { describe, expect, it } from 'vitest'
import { edgeColor } from './tilecolor.svelte'

const img = (w: number, h: number, f: (x: number, y: number) => [number, number, number, number]) => {
  const px = new Uint8ClampedArray(w * h * 4)
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) px.set(f(x, y), (y * w + x) * 4)
  return px
}

describe('tile color', () => {
  it('averages the edge, not the middle', () => {
    const px = img(10, 10, (x, y) => (x > 2 && x < 7 && y > 2 && y < 7 ? [255, 255, 255, 255] : [0, 0, 200, 255]))
    expect(edgeColor(px, 10, 10)).toBe('#0000c8')
  })
  it('ignores transparent edges and gives up on fully transparent ones', () => {
    const px = img(10, 10, (x) => (x === 0 ? [255, 0, 0, 255] : [0, 255, 0, 0]))
    expect(edgeColor(px, 10, 10)).toBe('#ff0000')
    expect(edgeColor(img(10, 10, () => [9, 9, 9, 0]), 10, 10)).toBeNull()
  })
})
