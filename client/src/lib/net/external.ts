import { isTauri } from '../vault/tauri-store'

const T = () => (globalThis as any).__TAURI__

/** The fingerprint in a desktop-bridge `fp_mismatch:<seen>` reply (the server's key changed), or null. */
export function fpMismatchFromBody(body: string): string | null {
  const m = /^fp_mismatch:([0-9A-Fa-f]{32})$/.exec(body.trim())
  return m ? m[1].toUpperCase() : null
}

/** Desktop app: open a link from chat in the system browser instead of inside the app (an outside
 *  page must never run in the app's window). Returns true when it handled the click. */
export function openExternal(url: string): boolean {
  if (!isTauri()) return false
  if (/^(https?:|mailto:)/i.test(url)) T().core.invoke('open_external', { url }).catch(() => {})
  return true // other schemes are simply not opened
}
