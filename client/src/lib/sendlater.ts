/** Send later (server internal/app/scheduled.go): quick time picks and labels. Pure (vitest sendlater.test.ts). */

export interface Scheduled { id: number; channel_id: number; thread_id?: number; body: string; send_at: number }

/** Quick picks: in 1 hour, this evening at 20:00 (if that is still more than 30 min away), tomorrow 9:00. */
export function quickTimes(now: Date): { label: string; at: number }[] {
  const out: { label: string; at: number }[] = [{ label: 'In 1 hour', at: now.getTime() + 3600_000 }]
  const eve = new Date(now); eve.setHours(20, 0, 0, 0)
  if (eve.getTime() - now.getTime() > 30 * 60_000) out.push({ label: 'This evening, 20:00', at: eve.getTime() })
  const tom = new Date(now); tom.setDate(tom.getDate() + 1); tom.setHours(9, 0, 0, 0)
  out.push({ label: 'Tomorrow, 9:00', at: tom.getTime() })
  return out
}

/** Server limits: at least 1 minute, at most 30 days ahead. '' when fine. */
export function timeProblem(at: number, now = Date.now()): string {
  if (!Number.isFinite(at)) return 'Pick a time.'
  if (at < now + 60_000) return 'Pick a time at least a minute from now.'
  if (at > now + 30 * 86400_000) return 'At most 30 days ahead.'
  return ''
}

/** "today 20:00", "tomorrow 9:00", "Fri 28 Nov 18:30" */
export function whenLabel(at: number, now = new Date(), fmt: (d: Date) => string = (d) => `${d.getHours()}:${String(d.getMinutes()).padStart(2, '0')}`): string {
  const d = new Date(at)
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const diff = Math.round((day(d) - day(now)) / 86400_000)
  if (diff === 0) return 'today ' + fmt(d)
  if (diff === 1) return 'tomorrow ' + fmt(d)
  return d.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' }) + ' ' + fmt(d)
}

/** value for <input type="datetime-local"> in local time */
export function localInput(at: number): string {
  const d = new Date(at), p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}
