import type { VaultStore } from './vault'

const T = () => (window as any).__TAURI__

export const isTauri = () => typeof window !== 'undefined' && !!T()

/** Desktop vault storage: encrypted by the Rust side with a key from the OS keychain. */
export function tauriStore(): VaultStore {
  return {
    async load() {
      const b: number[] | null = await T().core.invoke('vault_load')
      return b ? new Uint8Array(b) : null
    },
    async save(bytes) {
      await T().core.invoke('vault_save', { bytes: Array.from(bytes) })
    },
  }
}

/** decibel:// links opened from the OS: the one the app was started with, then live ones
 *  (browser click, second app launch). */
export function onDeepLink(fn: (url: string) => void) {
  if (!isTauri()) return
  T().event.listen('decibel-invite', (e: { payload: string }) => fn(e.payload))
  T().core.invoke('startup_invites').then((urls: string[] | null) => { for (const u of urls ?? []) fn(u) }).catch(() => {})
}
