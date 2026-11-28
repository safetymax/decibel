import { describe, expect, it, vi } from 'vitest'
vi.mock('./state/app.svelte', () => ({ app: { settings: {}, servers: [] } }))
import { fromDiscord } from './activity.svelte'

describe('fromDiscord', () => {
  it('maps a Discord activity', () => {
    expect(fromDiscord('Valheim', { details: ' In a dungeon ', state: 'Hard', timestamps: { start: 1795559000 }, party: { size: [2, 4] } }))
      .toEqual({ name: 'Valheim', details: 'In a dungeon', state: 'Hard', started_at: 1795559000000, party: [2, 4] })
  })
  it('prefers the activity name, ignores bad parties, null clears', () => {
    expect(fromDiscord('Proc', { name: 'Minecraft', party: { size: [5, 2] } })).toEqual({ name: 'Minecraft', details: undefined, state: undefined, started_at: undefined, party: undefined })
    expect(fromDiscord('x', null)).toBeNull()
  })
})
