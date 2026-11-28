import { describe, expect, it } from 'vitest'
import { loadEmoji, searchEmoji } from './emoji'

describe('emoji data', () => {
  it('has the standard groups with many emoji, no skin tone components', async () => {
    const g = await loadEmoji()
    expect(g.map((x) => x.id)).toContain('smileys_emotion')
    expect(g.map((x) => x.id)).not.toContain('component')
    expect(g.reduce((n, x) => n + x.items.length, 0)).toBeGreaterThan(1500)
  })
  it('searches by word starts', async () => {
    const g = await loadEmoji()
    expect(searchEmoji(g, 'thumbs up').map((x) => x.e)).toContain('👍')
    expect(searchEmoji(g, 'cat').length).toBeGreaterThan(3)
    expect(searchEmoji(g, '')).toEqual([])
    expect(searchEmoji(g, 'zzzzqq')).toEqual([])
  })
})
