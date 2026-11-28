import { describe, expect, it } from 'vitest'
import { VoiceGate, parseBinding, matches, formatBinding, bindingLabel } from './gate'
import { effectiveBitrate } from './engine'

const ev = (code: string, m: Partial<{ ctrlKey: boolean; altKey: boolean; shiftKey: boolean; metaKey: boolean }> = {}) =>
  ({ code, ctrlKey: false, altKey: false, shiftKey: false, metaKey: false, ...m })

describe('VoiceGate', () => {
  it('opens on speech and holds', () => {
    const g = new VoiceGate(-50, 300)
    expect(g.update(-80, 0)).toBe(false)
    expect(g.update(-30, 100)).toBe(true)
    expect(g.update(-80, 350)).toBe(true) // still in hold
    expect(g.update(-80, 401)).toBe(false)
  })
})

describe('bindings', () => {
  it('round-trips and matches exactly', () => {
    const s = formatBinding(ev('KeyV', { altKey: true }))
    expect(s).toBe('Alt+KeyV')
    const b = parseBinding(s)
    expect(matches(b, ev('KeyV', { altKey: true }))).toBe(true)
    expect(matches(b, ev('KeyV'))).toBe(false)
    expect(matches(b, ev('AltLeft', { altKey: true }))).toBe(false)
    expect(bindingLabel('Ctrl+Backquote')).toBe('Ctrl + `')
    expect(parseBinding('')).toBeNull()
  })
})

describe('effectiveBitrate', () => {
  it('caps by channel and lifts music mode', () => {
    expect(effectiveBitrate({ bitrateKbps: 64, musicMode: false }, 0)).toBe(64)
    expect(effectiveBitrate({ bitrateKbps: 64, musicMode: true }, 128)).toBe(128)
    expect(effectiveBitrate({ bitrateKbps: 256, musicMode: false }, 96)).toBe(96)
  })
})
