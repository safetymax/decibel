import { describe, expect, it } from 'vitest'
import { embedUrl } from './youtube'

describe('embedUrl', () => {
  it('uses the no-cookie player with start time', () => {
    expect(embedUrl({ provider: 'youtube', id: 'dQw4w9WgXcQ', start: 43 })).toBe('https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?autoplay=1&rel=0&modestbranding=1&start=43')
    expect(embedUrl({ provider: 'youtube', id: 'dQw4w9WgXcQ' })).not.toContain('start')
  })
  it('refuses anything that is not a video id', () => {
    expect(embedUrl({ provider: 'youtube', id: '../evil' })).toBe('')
    expect(embedUrl({ provider: 'youtube', id: 'x"onload=1' })).toBe('')
  })
})
