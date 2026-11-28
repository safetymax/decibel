import { describe, it, expect } from 'vitest'
import { shortcut, shortcutList } from './shortcuts'

const k = (key: string, m: Partial<{ ctrl: boolean; shift: boolean; alt: boolean }> = {}) => ({ key, ctrlKey: !!m.ctrl, shiftKey: !!m.shift, altKey: !!m.alt, metaKey: false })

describe('shortcuts', () => {
  it('Ctrl+Shift+D: debug normally, deafen with Discord shortcuts (debug then on Ctrl+Alt+Shift+D)', () => {
    expect(shortcut(k('D', { ctrl: true, shift: true }), false)).toBe('debug')
    expect(shortcut(k('D', { ctrl: true, shift: true }), true)).toBe('deafen')
    expect(shortcut(k('D', { ctrl: true, shift: true, alt: true }), true)).toBe('debug')
  })
  it('the rest', () => {
    expect(shortcut(k('M', { ctrl: true, shift: true }), false)).toBe('mute')
    expect(shortcut(k('k', { ctrl: true }), false)).toBe('switcher')
    expect(shortcut(k('/', { ctrl: true }), false)).toBe('shortcuts')
    expect(shortcut(k('ArrowUp', { alt: true, shift: true }), false)).toBe('prevUnread')
    expect(shortcut(k('ArrowDown', { alt: true }), false)).toBe('next')
    expect(shortcut(k('a'), false)).toBeNull()
  })
  it('the list matches the mode', () => {
    expect(shortcutList(true).some(([key, w]) => key === 'Ctrl+Shift+D' && /Deafen/.test(w))).toBe(true)
    expect(shortcutList(false).some(([key, w]) => key === 'Ctrl+Shift+D' && /Debug/.test(w))).toBe(true)
  })
})
