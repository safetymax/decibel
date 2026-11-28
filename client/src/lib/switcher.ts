// Ctrl+K quick switcher: rank items by a forgiving match (prefix > word start > in order).
export interface SwitchItem { id: string; label: string; detail: string; kind: 'channel' | 'voice' | 'friend' | 'server' | 'home'; unread?: boolean; go: () => void }

/** Score how well q matches label (higher is better), or -1 for no match. */
export function score(q: string, label: string): number {
  q = q.toLowerCase().trim(); const l = label.toLowerCase()
  if (!q) return 0
  if (l === q) return 1000
  if (l.startsWith(q)) return 800 - l.length
  const i = l.indexOf(q)
  if (i > 0 && /[\s\-_#@.]/.test(l[i - 1])) return 600 - i
  if (i >= 0) return 400 - i
  // Letters in order (e.g. "gnrl" -> general).
  let at = 0, gaps = 0
  for (const ch of q) { const k = l.indexOf(ch, at); if (k < 0) return -1; gaps += k - at; at = k + 1 }
  return 200 - gaps
}

export function rank(q: string, items: SwitchItem[], limit = 12): SwitchItem[] {
  if (!q.trim()) return [...items].sort((a, b) => Number(!!b.unread) - Number(!!a.unread)).slice(0, limit)
  return items.map((it) => ({ it, s: Math.max(score(q, it.label), score(q, it.detail) - 300) }))
    .filter((x) => x.s >= 0).sort((a, b) => b.s - a.s).slice(0, limit).map((x) => x.it)
}
