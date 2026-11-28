// Helpers for scheduled events (pure: tested).
import type { ServerEvent } from './state/messages'

const HOUR = 3600_000

/** Running now (between start and end; no end = 1 hour). */
export const isLive = (e: ServerEvent, now = Date.now()) => e.starts_at <= now && now < (e.ends_at || e.starts_at + HOUR)
export const isOver = (e: ServerEvent, now = Date.now()) => now >= (e.ends_at || e.starts_at + HOUR)

/** "Today 20:00", "Tomorrow 18:30", "Fri, Nov 28 20:00". */
export function when(ts: number, now = Date.now(), locale?: string, hour12?: boolean) {
  const d = new Date(ts), n = new Date(now)
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const diff = Math.round((day(d) - day(n)) / (24 * HOUR))
  const t = d.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit', hour12 })
  if (diff === 0) return `Today ${t}`
  if (diff === 1) return `Tomorrow ${t}`
  return `${d.toLocaleDateString(locale, { weekday: 'short', month: 'short', day: 'numeric' })} ${t}`
}

/** "in 25 min", "in 3 h", "live now", "ended". */
export function relative(e: ServerEvent, now = Date.now()) {
  if (isOver(e, now)) return 'ended'
  if (isLive(e, now)) return 'live now'
  const ms = e.starts_at - now
  if (ms < HOUR) return `in ${Math.max(1, Math.round(ms / 60_000))} min`
  if (ms < 48 * HOUR) return `in ${Math.round(ms / HOUR)} h`
  return `in ${Math.round(ms / (24 * HOUR))} days`
}

/** datetime-local input value <-> timestamp (local time). */
export function toLocalInput(ts: number) {
  const d = new Date(ts - new Date(ts).getTimezoneOffset() * 60_000)
  return d.toISOString().slice(0, 16)
}
export const fromLocalInput = (v: string) => new Date(v).getTime()

/** Home "Coming up": events that are live or start within `days`, across servers, soonest first. */
export function upcoming<S extends { events: ServerEvent[] }>(servers: S[], now = Date.now(), days = 7, max = 5) {
  const until = now + days * 24 * HOUR
  return servers
    .flatMap((s) => s.events.filter((e) => !isOver(e, now) && e.starts_at <= until).map((e) => ({ s, e })))
    .sort((a, b) => a.e.starts_at - b.e.starts_at)
    .slice(0, max)
}
