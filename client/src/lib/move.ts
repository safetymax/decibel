/** Server moves (server: decibel backup/restore + [server] moved_to). A server that moved announces
 *  the new address; the app follows only if the new address shows the SAME fingerprint (checked by
 *  the normal connection with the pinned key). Never a silent trust change. Pure (vitest move.test.ts). */

/** Is `to` a usable new address for a server now at `current`? host:port or [ipv6]:port, not the same. */
export function moveTarget(to: unknown, current: string): string | null {
  if (typeof to !== 'string') return null
  const t = to.trim().toLowerCase()
  if (!t || t === current.toLowerCase()) return null
  if (!/^[a-z0-9.-]{1,253}:\d{1,5}$/.test(t) && !/^\[[0-9a-f:]+\]:\d{1,5}$/.test(t)) return null
  const port = Number(t.slice(t.lastIndexOf(':') + 1))
  return port >= 1 && port <= 65535 ? t : null
}

/** What to tell the person after trying. */
export function moveNote(name: string, to: string, result: 'moved' | 'mismatch' | 'unreachable'): string {
  if (result === 'moved') return `${name} moved to ${to}. Decibel switched over for you.`
  if (result === 'mismatch') return `${name} says it moved to ${to}, but that address has a different server key. Decibel did not switch. Ask the host before you trust it.`
  return `${name} says it moved to ${to}, but that address can't be reached yet. Decibel will try again next time.`
}
