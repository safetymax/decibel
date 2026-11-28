import { describe, expect, it } from 'vitest'
import { suggestMentions, mentionQuery } from './mentions'

const ms = [
  { token: 't1', name: 'Max' },
  { token: 't2', name: 'Ana Lee' },
  { token: 't3', name: '🦊 Fox' },
  { token: 't4', name: 'Maxine' },
  { token: 't5', name: 'Tomax' },
]

describe('mentions', () => {
  it('suggests by word prefix, case-insensitive', () => {
    expect(suggestMentions('max', ms).map((x) => x.token)).toEqual(['t1', 't4', 't5'])
    expect(suggestMentions('LEE', ms).map((x) => x.token)).toEqual(['t2'])
  })
  it('handles names with spaces and emoji', () => {
    expect(suggestMentions('fox', ms).map((x) => x.token)).toEqual(['t3'])
    expect(suggestMentions('ana l', ms).map((x) => x.token)).toEqual(['t2'])
    expect(suggestMentions('🦊', ms).map((x) => x.token)).toEqual(['t3'])
  })
  it('no match returns empty', () => {
    expect(suggestMentions('zzz', ms)).toEqual([])
  })
  it('empty query lists everyone up to the limit', () => {
    expect(suggestMentions('', ms, 2).length).toBe(2)
  })
  it('finds the @query before the caret', () => {
    expect(mentionQuery('hi @ma', 6)).toEqual({ start: 3, query: 'ma' })
    expect(mentionQuery('@', 1)).toEqual({ start: 0, query: '' })
    expect(mentionQuery('mail@host', 9)).toBeNull()
    expect(mentionQuery('hi @ma there', 12)).toBeNull()
  })
})

import { channelQuery, suggestChannels } from './mentions'
describe('#-queries', () => {
  it('finds the query and suggests channels', () => {
    expect(channelQuery('look at #gen', 12)).toEqual({ start: 8, query: 'gen' })
    expect(channelQuery('issue#3', 7)).toBeNull()
    expect(suggestChannels('new', [{ id: 1, name: 'dev-news' }, { id: 2, name: 'news' }]).map((c) => c.id)).toEqual([2, 1])
  })
})
