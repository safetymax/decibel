import { isTauri } from './vault/tauri-store'

const T = () => (globalThis as any).__TAURI__

export interface UpdateInfo { version: string; current: string; notes: string | null; can_install: boolean; releases_page: string }
export type Bar = { text: string; action: 'restart' } | { text: string; action: 'download'; href: string } | { text: string; action: 'reload' }

/** What the update bar shows. `laterFor` is the version the user said "Later" to (hidden until next start). */
export function updateBar(info: UpdateInfo | null, laterFor: string | null, webNew = false): Bar | null {
  if (webNew && laterFor !== 'web') return { text: 'A new version of Decibel is installed on this computer.', action: 'reload' }
  if (!info || info.version === laterFor) return null
  return info.can_install
    ? { text: `Decibel ${info.version} is ready.`, action: 'restart' }
    : { text: `Decibel ${info.version} is available.`, action: 'download', href: info.releases_page }
}

/** Desktop app only: ask the Rust side (signed updates from the releases repo). */
export async function checkForUpdate(): Promise<UpdateInfo | null> {
  if (!isTauri()) return null
  return T().core.invoke('update_check')
}

/** Downloads, verifies, installs and restarts. Only call after the user clicked "Restart now". */
export async function installUpdate(): Promise<void> {
  await T().core.invoke('update_install')
}

/** The main script of a built page (`/assets/index-<hash>.js`), or null. */
export function mainScript(html: string): string | null {
  return html.match(/<script[^>]+src="([^"]*\/assets\/index-[^"]+\.js)"/)?.[1] ?? null
}

/** Web client only: has the local client been rebuilt since this page loaded? Compares the hashed main script. */
export async function webBuildChanged(): Promise<boolean> {
  if (isTauri() || !import.meta.env.PROD) return false
  const mine = mainScript(document.documentElement.outerHTML)
  if (!mine) return false
  const r = await fetch('/', { cache: 'no-store' })
  if (!r.ok) return false
  const now = mainScript(await r.text())
  return !!now && now !== mine
}
