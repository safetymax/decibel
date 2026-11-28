import { describe, it, expect } from 'vitest'
import { badgeCount } from './badge'

const srv = (mentions: number, unread: number[]) => ({ mentions: Array(mentions).fill({}), unread: Object.fromEntries(unread.map((id) => [id, true])), channels: [1, 2, 3].map((id) => ({ id, kind: 'text' })) })
const dm = { friends: { a: { unread: 2 }, b: { unread: 0 } }, groups: { g: { unread: 1 } } }

describe('app icon badge', () => {
  it('counts mentions and unread direct + group messages by default', () => {
    expect(badgeCount([srv(1, [1, 2]), srv(2, [])], dm, 'mentions')).toBe(1 + 2 + 2 + 1)
  })
  it('all: also unread channels, skipping muted ones', () => {
    expect(badgeCount([srv(0, [1, 2, 3])], null, 'all', (_s, id) => id === 3)).toBe(2)
  })
  it('off: nothing', () => {
    expect(badgeCount([srv(5, [1])], dm, 'off')).toBe(0)
  })
})
