import { describe, it, expect } from 'vitest'
import { Stick, type ScrollBox } from './stickscroll'

const box = (): ScrollBox => ({ scrollTop: 0, scrollHeight: 1000, clientHeight: 400 })

describe('Stick (chat scroll to newest)', () => {
  it('pins to the bottom', () => {
    const b = box(); const s = new Stick(() => b)
    s.pin()
    expect(b.scrollTop).toBe(1000)
  })
  it('content growing above (scroll anchoring moves the view down, far from the bottom) does not unstick', () => {
    const b = box(); const s = new Stick(() => b)
    s.pin(); b.scrollTop = 600 // browser clamps to max
    s.update()
    b.scrollHeight = 1600; b.scrollTop = 900 // a picture loaded; anchoring shifted the view down by 300
    s.update()
    expect(s.stick).toBe(true)
    s.pin()
    expect(b.scrollTop).toBe(1600)
  })
  it('scrolling up unsticks, coming back to the bottom sticks again', () => {
    const b = box(); const s = new Stick(() => b)
    b.scrollTop = 600; s.update()
    b.scrollTop = 300; s.update()
    expect(s.stick).toBe(false)
    s.pin()
    expect(b.scrollTop).toBe(300) // not pinned while reading history
    b.scrollTop = 590; s.update()
    expect(s.stick).toBe(true)
  })
  it('reset sticks again (new channel)', () => {
    const b = box(); const s = new Stick(() => b)
    b.scrollTop = 600; s.update(); b.scrollTop = 100; s.update()
    s.reset()
    expect(s.stick).toBe(true)
  })
})
