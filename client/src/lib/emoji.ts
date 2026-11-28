// The standard emoji set for the picker: bundled with the app (unicode-emoji-json, MIT), loaded
// lazily the first time the picker opens. Nothing is fetched from the internet.

export interface Emoji { e: string; n: string }
export interface EmojiGroup { id: string; label: string; icon: string; items: Emoji[] }

const ICONS: Record<string, string> = {
  smileys_emotion: 'smile', people_body: 'users', animals_nature: 'leaf', food_drink: 'coffee', travel_places: 'car',
  activities: 'gamepad', objects: 'bulb', symbols: 'heart', flags: 'flag',
}
// Newer emoji than this often show as empty boxes on Windows 10 and older Linux fonts.
const MAX_VERSION = 15.0

let cache: Promise<EmojiGroup[]> | null = null

/** All groups except "Component" (skin tone swatches). */
export function loadEmoji(): Promise<EmojiGroup[]> {
  cache ??= import('unicode-emoji-json/data-by-group.json').then((m) => {
    const data = (m.default ?? m) as { name: string; slug: string; emojis: { emoji: string; name: string; emoji_version: string }[] }[]
    return data.filter((g) => g.slug !== 'component').map((g) => ({
      id: g.slug, label: g.name, icon: ICONS[g.slug] ?? 'smile',
      items: g.emojis.filter((x) => parseFloat(x.emoji_version) <= MAX_VERSION).map((x) => ({ e: x.emoji, n: x.name })),
    }))
  })
  return cache
}

/** Search by name words ("thumbs up", "cat"): every word must match the start of a word in the name. */
export function searchEmoji(groups: EmojiGroup[], q: string, limit = 120): Emoji[] {
  const words = q.toLowerCase().split(/[\s_:]+/).filter(Boolean)
  if (!words.length) return []
  const out: Emoji[] = []
  for (const g of groups) for (const x of g.items) {
    const nw = x.n.toLowerCase().split(/[\s:-]+/)
    if (words.every((w) => nw.some((n) => n.startsWith(w)))) { out.push(x); if (out.length >= limit) return out }
  }
  return out
}

const RECENT = 'decibel.emoji.recent'
/** Recently used emoji on this device (a convenience, never synced). */
export function recentEmoji(): string[] {
  try { const v = JSON.parse(localStorage.getItem(RECENT) ?? '[]'); return Array.isArray(v) ? v.filter((x) => typeof x === 'string').slice(0, 24) : [] } catch { return [] }
}
export function useEmoji(e: string) {
  try { localStorage.setItem(RECENT, JSON.stringify([e, ...recentEmoji().filter((x) => x !== e)].slice(0, 24))) } catch { /* no storage */ }
}
