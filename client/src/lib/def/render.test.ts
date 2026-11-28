// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderEffect } from './render'
import { PRESETS } from './presets'
import { validateDEF, type DEF } from './validate'

function host() {
  const h = document.createElement('div')
  h.innerHTML = '<div data-fx="avatar"></div><div data-fx="name">Max</div>'
  document.body.appendChild(h)
  return h
}
const assets = (h: string) => `/f/${h}`
const particles: DEF = { v: 1, duration_ms: 4000, loop: true, trigger: 'always', layers: [{ kind: 'particles', shape: 'dot', color: '#ffffff', rate: 5, max: 10, life_ms: 1000, speed: 100, gravity: 0, area: 'card' }] }
const keyed: DEF = { v: 1, duration_ms: 4000, loop: true, trigger: 'always', layers: [{ kind: 'frame', target: 'avatar', color: '#ffd27f', width: 3, style: 'glow', keys: [{ at: 0, opacity: 300 }, { at: 1000, opacity: 1000 }] }] }

afterEach(() => { document.body.innerHTML = ''; vi.restoreAllMocks() })

describe('renderEffect', () => {
  it('render creates canvas only when particles are present', () => {
    const h = host()
    const a = renderEffect(h, PRESETS.find((p) => p.def.layers.every((l) => l.kind !== 'particles'))!.def, { reduceMotion: false, assets })
    expect(h.querySelector('canvas')).toBeNull()
    a.destroy()
    const b = renderEffect(h, particles, { reduceMotion: false, assets })
    expect(h.querySelector('canvas')).not.toBeNull()
    b.destroy()
    expect(h.querySelector('canvas')).toBeNull()
  })

  it('reduceMotion renders no animation frames', () => {
    const raf = vi.spyOn(globalThis, 'requestAnimationFrame')
    const h = host()
    const r = renderEffect(h, keyed, { reduceMotion: true, assets })
    expect(raf).not.toHaveBeenCalled()
    expect((h.querySelector('[data-fx=avatar]') as HTMLElement).style.opacity).toBe('0.3') // still frame at phase 0
    r.destroy()
  })

  it('animates keyed layers when motion is allowed', () => {
    const raf = vi.spyOn(globalThis, 'requestAnimationFrame')
    const r = renderEffect(host(), keyed, { reduceMotion: false, assets })
    expect(raf).toHaveBeenCalled()
    r.destroy()
  })

  it('name layer styles the name and destroy restores it', () => {
    const h = host()
    const name = h.querySelector('[data-fx=name]') as HTMLElement
    const r = renderEffect(h, { v: 1, duration_ms: 4000, loop: true, trigger: 'always', layers: [{ kind: 'name', colors: ['#ff0000', '#0000ff'], glow: 500 }] }, { reduceMotion: false, assets })
    expect(name.style.backgroundImage).toContain('linear-gradient')
    r.destroy()
    expect(name.style.backgroundImage).toBe('')
  })
})

describe('presets', () => {
  it('editor output passes validateDEF for every preset', () => {
    expect(PRESETS.length).toBeGreaterThanOrEqual(5)
    for (const p of PRESETS) expect(validateDEF(p.def), p.name).toMatchObject({ ok: true })
  })
})
