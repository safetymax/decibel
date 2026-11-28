// Home overview data, kept pure for tests: one inbox (mentions, DMs, groups, unread channels) and
// the list of friends who are around right now.

export type InboxFilter = 'all' | 'mentions' | 'dms' | 'channels'

export interface MentionLike { id: number; channel_id: number; created_at: number }
export interface ServerLike {
  hostPort: string
  status: string
  mentions: MentionLike[]
  channels: { id: number; kind: string; name: string }[]
  unread: Record<number, boolean>
  online: string[]
  members: Record<string, unknown>
  activities?: Record<string, { name: string }>
}
export interface FriendLike { account: string; name: string; state: string; unread: number; lastAt: number }
export interface GroupLike { id: string; name: string; unread: number; lastAt: number; members: unknown[] }

export type InboxRow<S> =
  | { kind: 'mention'; key: string; at: number; s: S; m: MentionLike }
  | { kind: 'dm'; key: string; at: number; f: FriendLike }
  | { kind: 'group'; key: string; at: number; g: GroupLike }
  | { kind: 'channel'; key: string; at: number; s: S; c: { id: number; kind: string; name: string } }

/** Everything new for me, newest first; unread channels (no time known) come last. */
export function inbox<S extends ServerLike>(servers: S[], friends: FriendLike[], groups: GroupLike[], mutedChannel: (s: S, id: number) => boolean = () => false): InboxRow<S>[] {
  const timed: InboxRow<S>[] = []
  for (const s of servers) for (const m of s.mentions) timed.push({ kind: 'mention', key: `m:${s.hostPort}:${m.id}`, at: m.created_at, s, m })
  for (const f of friends) if (f.state === 'friend' && f.unread > 0) timed.push({ kind: 'dm', key: `d:${f.account}`, at: f.lastAt, f })
  for (const g of groups) if (g.unread > 0) timed.push({ kind: 'group', key: `g:${g.id}`, at: g.lastAt, g })
  timed.sort((a, b) => b.at - a.at)
  const chans: InboxRow<S>[] = []
  for (const s of servers) {
    for (const c of s.channels) {
      if (!s.unread[c.id] || mutedChannel(s, c.id)) continue
      if (c.kind !== 'text' && c.kind !== 'forum') continue
      if (s.mentions.some((m) => m.channel_id === c.id)) continue // the mention row already leads there
      chans.push({ kind: 'channel', key: `c:${s.hostPort}:${c.id}`, at: 0, s, c })
    }
  }
  return [...timed, ...chans]
}

export function filterInbox<S>(rows: InboxRow<S>[], f: InboxFilter): InboxRow<S>[] {
  if (f === 'all') return rows
  if (f === 'mentions') return rows.filter((r) => r.kind === 'mention')
  if (f === 'dms') return rows.filter((r) => r.kind === 'dm' || r.kind === 'group')
  return rows.filter((r) => r.kind === 'channel')
}

export function inboxCounts<S>(rows: InboxRow<S>[]): Record<InboxFilter, number> {
  return {
    all: rows.length,
    mentions: filterInbox(rows, 'mentions').length,
    dms: filterInbox(rows, 'dms').length,
    channels: filterInbox(rows, 'channels').length,
  }
}

/** Friends who are online on a server we share, with what they are playing (if they share it). */
export function friendsAround<S extends ServerLike>(friends: FriendLike[], servers: S[]) {
  const out: { f: FriendLike; s: S; playing?: string }[] = []
  for (const f of friends) {
    if (f.state !== 'friend') continue
    const ready = servers.filter((s) => s.status === 'ready' && s.members[f.account])
    const on = ready.find((s) => s.online.includes(f.account))
    if (!on) continue
    const act = ready.map((s) => s.activities?.[f.account]).find(Boolean)
    out.push({ f, s: on, playing: act?.name })
  }
  // Playing something first, then by name.
  return out.sort((a, b) => Number(!!b.playing) - Number(!!a.playing) || a.f.name.localeCompare(b.f.name))
}
