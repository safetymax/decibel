// Reasons for reporting a message (same ids as the server's report.create).
export const REASONS: [string, string, string][] = [
  ['spam', 'Spam or scam', 'Ads, scam links, the same thing over and over'],
  ['harassment', 'Harassment', 'Bullying, threats or going after someone'],
  ['hate', 'Hate', 'Attacks on people for who they are'],
  ['nsfw', 'Sexual or graphic content', "In a place it doesn't belong"],
  ['danger', 'Someone may be in danger', 'Self-harm, threats of violence'],
  ['other', 'Something else', 'Tell the moderators below'],
]
export const reasonLabel = (id: string) => id === 'shared_ban' ? 'On a shared ban list' : REASONS.find(([r]) => r === id)?.[1] ?? id
/** A notice from a followed ban list (not a message): the server made it, message_id < 0. */
export const isBanNotice = (r: { message_id: number; reason: string }) => r.message_id < 0 && r.reason === 'shared_ban'

export interface Report {
  id: number; message_id: number; channel_id: number; reporter: string; author: string; author_name?: string
  body: string; reason: string; note: string; created_at: number; resolved_at?: number; resolved_by?: string; outcome?: string; mod_note?: string
}

/** One entry per reported message: newest report first, every reason and note collected. */
export function groupReports(rs: Report[]) {
  const by = new Map<number, { first: Report; reports: Report[] }>()
  for (const r of rs) {
    const g = by.get(r.message_id)
    if (g) g.reports.push(r)
    else by.set(r.message_id, { first: r, reports: [r] })
  }
  return [...by.values()]
}

export const OUTCOMES: Record<string, string> = { dismissed: 'Nothing wrong', removed: 'Message removed', warned: 'Writer warned', timed_out: 'Writer timed out', banned: 'Writer banned' }
