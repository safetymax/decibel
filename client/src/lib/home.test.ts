import { describe, expect, it } from 'vitest'
import { inbox, filterInbox, inboxCounts, friendsAround, type ServerLike } from './home'

const srv = (o: Partial<ServerLike> = {}): ServerLike => ({
  hostPort: 'a:1', status: 'ready', mentions: [], channels: [], unread: {}, online: [], members: {}, ...o,
})

describe('inbox', () => {
  const s = srv({
    mentions: [{ id: 5, channel_id: 1, created_at: 3000 }],
    channels: [{ id: 1, kind: 'text', name: 'general' }, { id: 2, kind: 'text', name: 'memes' }, { id: 3, kind: 'voice', name: 'Lounge' }, { id: 4, kind: 'text', name: 'muted' }],
    unread: { 1: true, 2: true, 3: true, 4: true },
  })
  const friends = [
    { account: 'f1', name: 'Jonas', state: 'friend', unread: 2, lastAt: 5000 },
    { account: 'f2', name: 'Lea', state: 'friend', unread: 0, lastAt: 9000 },
    { account: 'f3', name: 'Req', state: 'incoming', unread: 1, lastAt: 9999 },
  ]
  const groups = [{ id: 'g', name: 'Squad', unread: 1, lastAt: 1000, members: [] }]
  const rows = inbox([s], friends, groups, (_s, id) => id === 4)

  it('puts timed rows newest first, then unread channels', () => {
    expect(rows.map((r) => r.key)).toEqual(['d:f1', 'm:a:1:5', 'g:g', 'c:a:1:2'])
  })
  it('skips read DMs, requests, voice channels, muted channels and channels already in a mention', () => {
    expect(rows.some((r) => r.key === 'd:f2' || r.key === 'd:f3' || r.key === 'c:a:1:3' || r.key === 'c:a:1:4' || r.key === 'c:a:1:1')).toBe(false)
  })
  it('filters and counts', () => {
    expect(filterInbox(rows, 'dms').map((r) => r.key)).toEqual(['d:f1', 'g:g'])
    expect(inboxCounts(rows)).toEqual({ all: 4, mentions: 1, dms: 2, channels: 1 })
  })
})

describe('friendsAround', () => {
  it('lists online friends on shared servers, players first', () => {
    const a = srv({ members: { f1: {}, f2: {}, f4: {} }, online: ['f1', 'f2'], activities: { f2: { name: 'Valheim' } } })
    const down = srv({ hostPort: 'b:1', status: 'closed', members: { f4: {} }, online: ['f4'] })
    const fr = [
      { account: 'f1', name: 'Anna', state: 'friend', unread: 0, lastAt: 0 },
      { account: 'f2', name: 'Ben', state: 'friend', unread: 0, lastAt: 0 },
      { account: 'f4', name: 'Off', state: 'friend', unread: 0, lastAt: 0 },
    ]
    const out = friendsAround(fr, [a, down])
    expect(out.map((x) => [x.f.name, x.playing])).toEqual([['Ben', 'Valheim'], ['Anna', undefined]])
  })
})
