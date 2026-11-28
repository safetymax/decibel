import { idbKV } from '../idb'
import type { VaultStore } from './vault'

/**
 * Browser vault storage: the vault blob is AES-GCM encrypted with a
 * non-extractable key that also lives in IndexedDB. Scripts on the page can use
 * the key but cannot export it, so a copied IndexedDB file alone is not enough.
 */
export function idbStore(dbName = 'decibel-vault'): VaultStore & { rawForTest(): Promise<Uint8Array | null> } {
  const kv = idbKV(dbName)
  async function key(): Promise<CryptoKey> {
    let k = await kv.get<CryptoKey>('wrap')
    if (!k) {
      k = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt'])
      await kv.set('wrap', k)
    }
    return k
  }
  return {
    async load() {
      const rec = await kv.get<{ iv: Uint8Array; ct: ArrayBuffer }>('vault')
      if (!rec) return null
      return new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: rec.iv }, await key(), rec.ct))
    },
    async save(bytes) {
      const iv = crypto.getRandomValues(new Uint8Array(12))
      const ct = await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, await key(), bytes)
      await kv.set('vault', { iv, ct })
    },
    async rawForTest() {
      const rec = await kv.get<{ ct: ArrayBuffer }>('vault')
      return rec ? new Uint8Array(rec.ct) : null
    },
  }
}
