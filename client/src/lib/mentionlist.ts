// Shared helpers for mention lists (Home overview + Home > Mentions).
import type { ServerState } from './state/server.svelte'
import type { Message } from './state/messages'

/** Message text for a preview line: mentions shown as @Name, markup kept short. */
export function previewText(s: ServerState, m: Message) {
  const t = m.body.replace(/<@(db1-[a-z2-7]{52})>/g, (_, tok) => '@' + s.displayName(tok)).replace(/<#(\d{1,15})>/g, (_: string, id: string) => '#' + (s.channels.find((c) => c.id === Number(id))?.name ?? 'deleted-channel')).replace(/<@(everyone|here)>/g, '@$1').replace(/\s+/g, ' ').trim()
  return t || (m.attachments.length ? 'Sent a file' : '')
}

export function ago(ms: number, now = Date.now()) {
  const d = (now - ms) / 1000
  if (d < 60) return 'just now'
  if (d < 3600) return `${Math.floor(d / 60)} min ago`
  if (d < 86400) return `${Math.floor(d / 3600)} h ago`
  return new Date(ms).toLocaleDateString()
}

export type Row = { s: ServerState; m: Message }

/** Merge pages from several servers into one list, newest first, without duplicates. */
export function mergeRows(a: Row[], b: Row[]): Row[] {
  const seen = new Set(a.map((r) => r.s.hostPort + ':' + r.m.id))
  return [...a, ...b.filter((r) => !seen.has(r.s.hostPort + ':' + r.m.id))].sort((x, y) => y.m.created_at - x.m.created_at)
}
