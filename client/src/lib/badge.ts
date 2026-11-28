// The number on the app icon (tray + taskbar), Dev News wish #2.
// 'mentions' (default): mentions + unread direct and group messages, the things meant for you.
// 'all': also counts each unread channel (except muted ones). 'off': no number.
export type BadgeMode = 'mentions' | 'all' | 'off'

type ServerLike = { mentions: unknown[]; unread: Record<number, boolean>; channels: { id: number; kind: string }[] }
type DmLike = { friends: Record<string, { unread: number; state?: string }>; groups: Record<string, { unread: number }> } | null | undefined

export function badgeCount(servers: ServerLike[], dm: DmLike, mode: BadgeMode, muted: (s: ServerLike, channelId: number) => boolean = () => false): number {
  if (mode === 'off') return 0
  let n = 0
  for (const s of servers) {
    n += s.mentions.length
    if (mode === 'all') for (const c of s.channels) if (s.unread[c.id] && !muted(s, c.id)) n++
  }
  for (const f of Object.values(dm?.friends ?? {})) n += f.unread || 0
  for (const g of Object.values(dm?.groups ?? {})) n += g.unread || 0
  return n
}
