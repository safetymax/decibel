// The one channel order used everywhere (sidebar, server settings): channels without a category
// first, then each category with its channels, in their saved order (what you drag is what you get).
export interface TreeChannel { id: number; kind: string; position: number; parent_id?: number | null }
const byPos = (a: TreeChannel, b: TreeChannel) => a.position - b.position || a.id - b.id

export function channelTree<C extends TreeChannel>(all: C[]) {
  const cats = all.filter((c) => c.kind === 'category').sort((a, b) => a.position - b.position || a.id - b.id)
  const chans = all.filter((c) => c.kind !== 'category').sort(byPos) // unknown kinds too: shown as 'needs a newer Decibel'
  const loose = chans.filter((c) => !c.parent_id || !cats.some((k) => k.id === c.parent_id))
  return { loose, cats: cats.map((c) => ({ cat: c, items: chans.filter((t) => t.parent_id === c.id) })) }
}

/** Where a dragged row is dropped: before/after a channel or category row. */
export interface DropTarget { kind: 'chan' | 'cat'; id: number; after: boolean }

/** channel.reorder items for dropping `dragId` on `t`, or null if nothing changes / not allowed.
 *  Channels: before/after another channel (taking its category), or onto a category header (first in it).
 *  Categories: before/after another category. */
export function dropItems<C extends TreeChannel>(all: C[], dragId: number, t: DropTarget): { id: number; parent_id: number | null; position: number }[] | null {
  const me = all.find((c) => c.id === dragId)
  const target = all.find((c) => c.id === t.id)
  if (!me || !target || dragId === t.id) return null
  if (me.kind === 'category') {
    if (target.kind !== 'category') return null
    const cats = all.filter((c) => c.kind === 'category' && c.id !== dragId).sort(byPos)
    cats.splice(cats.indexOf(target) + (t.after ? 1 : 0), 0, me)
    return cats.map((c, i) => ({ id: c.id, parent_id: null, position: i }))
  }
  let parent: number | null, at: number
  const sibsOf = (p: number | null) => all.filter((c) => c.kind !== 'category' && c.id !== dragId && (c.parent_id ?? null) === p).sort(byPos)
  let sibs: C[]
  if (t.kind === 'cat' && target.kind === 'category') {
    parent = target.id; sibs = sibsOf(parent); at = 0
  } else {
    parent = target.parent_id ?? null; sibs = sibsOf(parent); at = sibs.indexOf(target) + (t.after ? 1 : 0)
  }
  sibs.splice(at, 0, me)
  const items = sibs.map((c, i) => ({ id: c.id, parent_id: parent, position: i }))
  const same = (me.parent_id ?? null) === parent && items.every((it) => all.find((c) => c.id === it.id)!.position === it.position)
  return same ? null : items
}
