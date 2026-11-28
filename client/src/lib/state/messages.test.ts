import { describe, expect, it } from 'vitest'
import { mergeMessages, groupMessages } from './messages'

const m = (id: number, author = 'a', created_at = id * 1000) => ({ id, channel_id: 1, author, body: String(id), reply_to: null, created_at, edited_at: 0, attachments: [], reactions: [] })

describe('message store', () => {
  it('dedups msg.new after own send', () => {
    let list = mergeMessages([], [m(1)])
    list = mergeMessages(list, [m(2)]) // reply to own send
    list = mergeMessages(list, [m(2)]) // msg.new broadcast of the same message
    expect(list.map((x) => x.id)).toEqual([1, 2])
  })
  it('history paging merges without duplicates', () => {
    const live = mergeMessages([], [m(5), m(6)])
    const page = [m(5), m(4), m(3)] // newest first, overlapping
    expect(mergeMessages(live, page).map((x) => x.id)).toEqual([3, 4, 5, 6])
  })
  it('newer copy wins (edits)', () => {
    const list = mergeMessages([m(1)], [{ ...m(1), body: 'edited', edited_at: 5 }])
    expect(list[0].body).toBe('edited')
  })
  it('groups consecutive messages by author within 5 minutes', () => {
    const g = groupMessages([m(1, 'a', 0), m(2, 'a', 60_000), m(3, 'b', 61_000), m(4, 'b', 61_000 + 6 * 60_000)])
    expect(g.map((x) => x.messages.map((y) => y.id))).toEqual([[1, 2], [3], [4]])
  })
})

import { addPending, settlePending, failPending, settleEcho } from './messages'

const pend = (nonce: string, body = 'hi', author = 'me') => ({ id: -1, channel_id: 1, author, body, reply_to: null, created_at: 9e9, edited_at: 0, attachments: [], reactions: [], pending: 'sending' as const, nonce })

describe('optimistic sends', () => {
  it('pending messages stay after real ones', () => {
    let list = addPending([m(1)], pend('n1'))
    list = mergeMessages(list, [m(2)])
    expect(list.map((x) => x.nonce ?? x.id)).toEqual([1, 2, 'n1'])
  })
  it('pending message is replaced by the server copy, not duplicated (reply first)', () => {
    let list = addPending([m(1)], pend('n1'))
    const real = { ...m(2, 'me'), body: 'hi' }
    list = settlePending(list, 'n1', real)
    list = settleEcho(list, real, 'me') // msg.new echo arrives after the reply
    list = mergeMessages(list, [real])
    expect(list.map((x) => x.id)).toEqual([1, 2])
    expect(list.some((x) => x.pending)).toBe(false)
  })
  it('pending message is replaced by the server copy, not duplicated (echo first)', () => {
    let list = addPending([m(1)], pend('n1'))
    const real = { ...m(2, 'me'), body: 'hi' }
    list = settleEcho(list, real, 'me')
    expect(list.map((x) => x.id)).toEqual([1, 2])
    list = settlePending(list, 'n1', real) // request reply arrives after
    expect(list.map((x) => x.id)).toEqual([1, 2])
  })
  it('echo settles only the oldest matching pending message', () => {
    let list = addPending(addPending([], pend('a')), pend('b'))
    list = settleEcho(list, { ...m(5, 'me'), body: 'hi' }, 'me')
    expect(list.map((x) => x.nonce ?? x.id)).toEqual([5, 'b'])
  })
  it("someone else's identical message does not settle mine", () => {
    const list = settleEcho(addPending([], pend('a')), { ...m(5, 'other'), body: 'hi' }, 'me')
    expect(list.map((x) => x.nonce ?? x.id)).toEqual([5, 'a'])
  })
  it('failed message keeps its text for retry', () => {
    const list = failPending(addPending([], pend('n1', 'keep me')), 'n1')
    expect(list[0]).toMatchObject({ pending: 'failed', body: 'keep me', nonce: 'n1' })
  })
})

describe('webhook groups', () => {
  it('splits groups by webhook name even with the same stand-in author', async () => {
    const { groupMessages } = await import('./messages')
    const base = { channel_id: 1, author: 'hook', reply_to: null, edited_at: 0, attachments: [], reactions: [] }
    const g = groupMessages([
      { ...base, id: 1, body: 'a', created_at: 1000, webhook: 'GitHub' },
      { ...base, id: 2, body: 'b', created_at: 2000, webhook: 'GitHub' },
      { ...base, id: 3, body: 'c', created_at: 3000, webhook: 'CI bot' },
    ] as any)
    expect(g.map((x) => [x.webhook, x.messages.length])).toEqual([['GitHub', 2], ['CI bot', 1]])
  })
})

import { listKey } from './server.svelte'
describe('thread message lists', () => {
  it('keeps thread replies under -root, channel messages under the channel', () => {
    expect(listKey({ channel_id: 4 })).toBe(4)
    expect(listKey({ channel_id: 4, thread_id: 17 })).toBe(-17)
  })
})

describe('imported messages', () => {
  it('group per imported writer and carry the origin', async () => {
    const { groupMessages } = await import('./messages')
    const base = { channel_id: 1, body: 'x', reply_to: null, edited_at: 0, attachments: [], reactions: [] }
    const gs = groupMessages([
      { ...base, id: 1, author: 'k1', webhook: 'lea', origin: 'discord', created_at: 1000 },
      { ...base, id: 2, author: 'k1', webhook: 'lea', origin: 'discord', created_at: 2000 },
      { ...base, id: 3, author: 'k2', webhook: 'tom', origin: 'discord', created_at: 3000 },
    ] as any)
    expect(gs.map((g) => [g.webhook, g.origin, g.messages.length])).toEqual([['lea', 'discord', 2], ['tom', 'discord', 1]])
  })
})
