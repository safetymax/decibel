// Clock times that follow the user's setting (system, 12 h or 24 h).
import { app } from './state/app.svelte'

export function hour12(): boolean | undefined {
  const c = app.settings.clock
  return c === '12' ? true : c === '24' ? false : undefined
}
/** The hour style: "7:29 PM" on a 12-hour clock, "19:29" / "09:05" on a 24-hour clock. */
export function hourStyle(): 'numeric' | '2-digit' {
  const h12 = hour12() ?? new Intl.DateTimeFormat([], { hour: 'numeric' }).resolvedOptions().hour12
  return h12 ? 'numeric' : '2-digit'
}
export const fmtTime = (ts: number) => new Date(ts).toLocaleTimeString([], { hour: hourStyle(), minute: '2-digit', hour12: hour12() })
