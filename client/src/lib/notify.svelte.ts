// Desktop notifications: mentions, replies, DMs and event reminders while Decibel isn't focused.
// Desktop app: native notifications through Rust (Windows: our own toast, a click opens the app at
// the message). Browser: the Notification API, after the user allowed it.
// The pop-up itself is always silent; a soft Decibel sound plays when the user keeps it on
// (Settings > Notifications > Sound), so it sounds the same everywhere and can be switched off.
import { softCue } from './voice/sounds'

const T = () => (globalThis as any).__TAURI__

/** Set from the settings (app.applySettings). */
export const notifyPrefs = { sound: () => true }

/** What happened to the last notifications (Settings > Notifications shows the last error; the
 *  debug panel can read the whole list). */
export const notifyLog: { at: number; title: string; ok: boolean; error?: string }[] = []
let lastError = $state<string | null>(null)
export const notifyState = { get lastError() { return lastError } }

const clicks = new Map<number, () => void>()
let nextId = 1
let listening = false

function listen() {
  if (listening || !T()?.event) return
  listening = true
  T().event.listen('notify-click', (e: { payload: number }) => {
    const f = clicks.get(e.payload)
    clicks.delete(e.payload)
    f?.()
  })
}

export function focused() {
  return typeof document !== 'undefined' && document.hasFocus() && document.visibilityState === 'visible'
}

export async function notifyPermission(): Promise<'granted' | 'denied' | 'default'> {
  if (T()?.core) return 'granted'
  if (typeof Notification === 'undefined') return 'denied'
  if (Notification.permission === 'default') return await Notification.requestPermission()
  return Notification.permission
}

/** Why the desktop app couldn't register for notifications at start (Windows), if it couldn't. */
export async function notifySetupProblem(): Promise<string | null> {
  if (!T()?.core) return null
  try { return (await T().core.invoke('notify_status')) ?? null } catch { return null }
}

function record(title: string, error?: string) {
  notifyLog.push({ at: Date.now(), title, ok: !error, error })
  if (notifyLog.length > 50) notifyLog.shift()
  lastError = error ?? null
  if (error) console.warn('[notify]', title, error)
}

/** Show a notification. Resolves to an error text when the system refused it. */
export async function notify(title: string, body: string, onClick?: () => void): Promise<string | null> {
  const text = body.length > 160 ? body.slice(0, 157) + '…' : body
  if (notifyPrefs.sound()) softCue('notify', 0.05)
  if (T()?.core) {
    listen()
    const id = nextId++
    if (onClick) {
      clicks.set(id, onClick)
      if (clicks.size > 100) clicks.delete(clicks.keys().next().value!)
    }
    try {
      await T().core.invoke('notify', { title, body: text, id })
      record(title)
      return null
    } catch (e) {
      clicks.delete(id)
      record(title, String(e))
      return String(e)
    }
  }
  if (typeof Notification === 'undefined') { record(title, 'This browser has no notifications.'); return notifyState.lastError }
  if (Notification.permission !== 'granted') { record(title, 'Notifications are blocked for this page in the browser.'); return notifyState.lastError }
  try {
    const n = new Notification(title, { body: text, silent: true, tag: title })
    n.onclick = () => { window.focus(); onClick?.(); n.close() }
    record(title)
    return null
  } catch (e) {
    record(title, String(e))
    return String(e)
  }
}
