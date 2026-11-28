import { describe, it, expect } from 'vitest'
import { overlayPeople } from './overlay.svelte'

const p = (token: string, extra = {}) => ({ token, speaking: false, muted: false, deafened: false, server_muted: false, server_deafened: false, ...extra })

describe('overlay rows', () => {
  it('keeps the voice order, marks me, speaking, muted (also by a moderator) and weak connections', () => {
    const rows = overlayPeople([p('a', { speaking: true }), p('b', { server_muted: true, net: 'weak' })], (t) => ({ a: 'ana', b: 'Jonas' })[t]!, () => '', 'b')
    expect(rows.map((r) => r.name)).toEqual(['ana', 'Jonas'])
    expect(rows[0]).toMatchObject({ initial: 'A', speaking: true, me: false })
    expect(rows[1]).toMatchObject({ muted: true, me: true, net: 'weak' })
    expect(rows[0].color).toMatch(/^#/)
  })
  it('falls back for missing names and uses role colors', () => {
    const [r] = overlayPeople([p('x')], () => '', () => '#123456', 'me')
    expect(r).toMatchObject({ name: 'Someone', initial: 'S', color: '#123456' })
  })
})
