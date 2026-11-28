import { describe, expect, it } from 'vitest'
import { channelTree } from './channels'

describe('channelTree', () => {
  it('puts channels without a category first and groups the rest (the live test server case)', () => {
    const t = channelTree([
      { id: 1, kind: 'category', position: 0, parent_id: null },
      { id: 3, kind: 'voice', position: 0, parent_id: null },
      { id: 2, kind: 'text', position: 1, parent_id: 1 },
    ])
    expect(t.loose.map((c) => c.id)).toEqual([3])
    expect(t.cats.map((g) => [g.cat.id, g.items.map((c) => c.id)])).toEqual([[1, [2]]])
  })
  it('saved order inside a category (voice can sit between text); unknown parent counts as no category', () => {
    const t = channelTree([
      { id: 1, kind: 'category', position: 0 },
      { id: 4, kind: 'voice', position: 0, parent_id: 1 },
      { id: 5, kind: 'text', position: 2, parent_id: 1 },
      { id: 6, kind: 'text', position: 1, parent_id: 1 },
      { id: 7, kind: 'text', position: 0, parent_id: 99 },
    ])
    expect(t.cats[0].items.map((c) => c.id)).toEqual([4, 6, 5])
    expect(t.loose.map((c) => c.id)).toEqual([7])
  })
})

import { dropItems } from './channels'
describe('dropItems (drag handles)', () => {
  const chs = [
    { id: 1, kind: 'category', position: 0, parent_id: null },
    { id: 9, kind: 'category', position: 1, parent_id: null },
    { id: 2, kind: 'text', position: 0, parent_id: 1 },
    { id: 3, kind: 'text', position: 1, parent_id: 1 },
    { id: 4, kind: 'voice', position: 0, parent_id: null },
  ]
  it('the live case: a loose voice channel dropped on a category header goes first into it', () => {
    expect(dropItems(chs, 4, { kind: 'cat', id: 1, after: false })).toEqual([
      { id: 4, parent_id: 1, position: 0 }, { id: 2, parent_id: 1, position: 1 }, { id: 3, parent_id: 1, position: 2 }])
  })
  it('between channels, voice and text mix freely', () => {
    expect(dropItems(chs, 4, { kind: 'chan', id: 2, after: true })).toEqual([
      { id: 2, parent_id: 1, position: 0 }, { id: 4, parent_id: 1, position: 1 }, { id: 3, parent_id: 1, position: 2 }])
  })
  it('reorders categories; categories only drop on categories; no-op returns null', () => {
    expect(dropItems(chs, 9, { kind: 'cat', id: 1, after: false })).toEqual([{ id: 9, parent_id: null, position: 0 }, { id: 1, parent_id: null, position: 1 }])
    expect(dropItems(chs, 9, { kind: 'chan', id: 2, after: false })).toBeNull()
    expect(dropItems(chs, 3, { kind: 'chan', id: 2, after: true })).toBeNull()
    expect(dropItems(chs, 2, { kind: 'chan', id: 2, after: true })).toBeNull()
  })
})

describe('channels from newer servers', () => {
  it('keeps unknown channel kinds in the tree (shown as needing an update), not hidden', () => {
    const t = channelTree([{ id: 1, kind: 'category', name: 'c', parent_id: null, position: 0 }, { id: 2, kind: 'forum', name: 'f', parent_id: 1, position: 0 }, { id: 3, kind: 'app', name: 'a', parent_id: null, position: 0 }] as any)
    expect(t.cats[0].items.map((c) => c.id)).toEqual([2])
    expect(t.loose.map((c) => c.id)).toEqual([3])
  })
})
