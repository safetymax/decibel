import { describe, expect, it, vi } from 'vitest'

const settings: Record<string, unknown> = {}
const voice: any = { status: 'idle', server: null, channelId: 0 }
vi.mock('./state/app.svelte', () => ({ app: { settings } }))
vi.mock('./voice/voice.svelte', () => ({ voice }))
const { discordPresence } = await import('./discordpresence.svelte')

describe('discordPresence.activity', () => {
  it('shows nothing unless turned on, then Using Decibel, then voice without names', () => {
    expect(discordPresence.activity()).toBeNull()
    settings.discordPresence = true
    expect(discordPresence.activity()?.details).toBe('Using Decibel')
    voice.status = 'connected'
    voice.channelId = 7
    voice.server = { hostPort: 'h:1', server: { name: 'Friday Club' }, channels: [{ id: 7, name: 'Lounge', user_limit: 5 }], voice: { 7: [{}, {}] } }
    const a: any = discordPresence.activity()
    expect(a.details).toBe('In a voice channel')
    expect(a.state).toBe('on Decibel')
    expect(a.party.size).toEqual([2, 5])
    expect(JSON.stringify(a)).not.toContain('Friday')
  })
  it('shows server and channel only when allowed, and voice only when allowed', () => {
    settings.discordShowServer = true
    const a: any = discordPresence.activity()
    expect(a.details).toBe('In Lounge')
    expect(a.state).toBe('on Friday Club')
    settings.discordShowVoice = false
    expect(discordPresence.activity()?.details).toBe('Using Decibel')
  })
})
