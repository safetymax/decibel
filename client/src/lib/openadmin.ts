// Open a server's browser admin panel with a one-time sign-in link (server menu, and the app's
// server settings Overview). The desktop app opens it in its own window; in a browser, a
// self-signed server's certificate isn't trusted, so the note explains where to open it instead.
import { adminLink } from './adminlink'
import { openExternal } from './net/external'
import type { ServerState } from './state/server.svelte'

export const SELF_SIGNED_NOTE = "This server makes its own certificate, which browsers don't trust. Open its admin panel on the computer the server runs on: use the Decibel Server shortcut there, or run `decibel admin-link --open`. To open it from anywhere, give the server a real certificate (for example with Tailscale)."

/** The sign-in part of an admin link (after '#'), for the desktop app's own admin window. */
export function loginFragment(link: string): string { return link.slice(link.indexOf('#') + 1) }

export async function openAdminPanel(server: ServerState): Promise<string> {
  // Desktop app: its own admin window, through the app's connection (trusted by fingerprint, so no
  // tunnel and no browser warning; UX review H6). Rust: desktop/src-tauri/src/adminwin.rs.
  const T = (globalThis as any).__TAURI__
  if (T?.core) {
    const link = adminLink('https://' + server.hostPort, server.fp, server.keys)
    try { await T.core.invoke('open_admin_window', { hostPort: server.hostPort, fp: server.fp, fragment: loginFragment(link), title: server.server.name || server.hostPort }); return '' }
    catch (e) { return 'The admin panel could not open: ' + String(e) }
  }
  const insecure = !!(server.conn as any)['o']?.insecure
  let tls = ''
  try { tls = (await (await fetch(server.baseUrl() + '/api/label')).json()).tls ?? '' } catch { /* offline */ }
  if (tls === 'self') return SELF_SIGNED_NOTE
  const link = adminLink(`${insecure ? 'http' : 'https'}://${server.hostPort}`, server.fp, server.keys)
  if (!openExternal(link)) window.open(link, '_blank', 'noopener')
  return ''
}
