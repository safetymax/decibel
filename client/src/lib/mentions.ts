export interface MentionCandidate { token: string; name: string }

/** Members matching an @-query: first names (or a word in them) starting with the query, then names containing it.
 *  Case-insensitive; each tier is sorted by name. Works for names with spaces and emoji. */
export function suggestMentions(query: string, members: MentionCandidate[], limit = 8): MentionCandidate[] {
  const q = query.toLocaleLowerCase()
  const byName = [...members].sort((a, b) => a.name.localeCompare(b.name))
  if (!q) return byName.slice(0, limit)
  const prefix: MentionCandidate[] = [], sub: MentionCandidate[] = []
  for (const m of byName) {
    const n = m.name.toLocaleLowerCase()
    if (n.startsWith(q) || n.split(/\s+/).some((w) => w.startsWith(q))) prefix.push(m)
    else if (n.includes(q)) sub.push(m)
  }
  return [...prefix, ...sub].slice(0, limit)
}

/** The @-query the caret is in: "@" at the start or after whitespace, up to the caret, no spaces. */
export function mentionQuery(text: string, caret: number): { start: number; query: string } | null {
  const m = /(^|\s)@([^\s@<>]*)$/.exec(text.slice(0, caret))
  return m ? { start: m.index + m[1].length, query: m[2] } : null
}

/** The #-query the caret is in (channel tags): "#" at the start or after whitespace. */
export function channelQuery(text: string, caret: number): { start: number; query: string } | null {
  const m = /(^|\s)#([^\s#<>]*)$/.exec(text.slice(0, caret))
  return m ? { start: m.index + m[1].length, query: m[2] } : null
}

/** Channels for a #-query: name starts with it first, then contains it. */
export function suggestChannels<C extends { id: number; name: string }>(query: string, chans: C[], limit = 8): C[] {
  const q = query.toLowerCase()
  const pre = chans.filter((c) => c.name.toLowerCase().startsWith(q)), sub = chans.filter((c) => !c.name.toLowerCase().startsWith(q) && c.name.toLowerCase().includes(q))
  return [...pre, ...sub].slice(0, limit)
}
