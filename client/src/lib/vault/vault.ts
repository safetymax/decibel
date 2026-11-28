import { argon2idAsync } from '@noble/hashes/argon2.js'
import { bytesToHex, hexToBytes, utf8ToBytes } from '@noble/hashes/utils.js'
import { derivePersonaSeed } from '../crypto/ident'
import { keyPairFromSeed, type KeyPair } from '../crypto/keys'
import { b64d, b64e } from '../net/b64'

/** Raw vault persistence; the store is responsible for encryption at rest. */
export interface VaultStore {
  load(): Promise<Uint8Array | null>
  save(bytes: Uint8Array): Promise<void>
}

export type IdentityMode = 'persona' | 'main'

export interface ServerMembership {
  hostPort: string
  fp: string
  mode: IdentityMode
  name?: string
  addedAt: number
}

export interface Account {
  id: string
  label: string
  created: number
  servers: ServerMembership[]
}

interface StoredAccount extends Account { seed: string }
interface VaultData { v: 1; active: string | null; accounts: StoredAccount[] }

export interface KdfParams { m: number; t: number; p: number }
export const DEFAULT_KDF: KdfParams = { m: 65536, t: 3, p: 1 }

type Listener = () => void

/** Holds any number of accounts (each a 32-byte master seed) and derives per-server keys. */
export class Vault {
  private data: VaultData = { v: 1, active: null, accounts: [] }
  private listeners = new Set<Listener>()
  private constructor(private store: VaultStore) {}

  static async open(store: VaultStore): Promise<Vault> {
    const v = new Vault(store)
    const raw = await store.load()
    if (raw) v.data = JSON.parse(new TextDecoder().decode(raw))
    return v
  }

  subscribe(fn: Listener) { this.listeners.add(fn); fn(); return () => { this.listeners.delete(fn) } }

  /**
   * Every change re-reads the stored vault, applies the change, and writes it back,
   * serialised with a Web Lock when available. So two tabs (or a stale copy) never
   * drop each other's accounts.
   */
  private async mutate<T>(fn: (d: VaultData) => T): Promise<T> {
    const run = async () => {
      const raw = await this.store.load()
      if (raw) this.data = JSON.parse(new TextDecoder().decode(raw))
      const out = fn(this.data)
      await this.store.save(utf8ToBytes(JSON.stringify(this.data)))
      return out
    }
    const locks = typeof navigator !== 'undefined' ? (navigator as any).locks : undefined
    const out: T = locks ? await locks.request('decibel-vault', run) : await run()
    this.listeners.forEach((f) => f())
    return out
  }

  accounts(): Account[] { return this.data.accounts.map(({ seed: _s, ...a }) => a) }
  get activeId() { return this.data.active }
  get active(): Account | undefined { return this.accounts().find((a) => a.id === this.data.active) }

  async create(label: string): Promise<Account> {
    return this.importSeed(label, crypto.getRandomValues(new Uint8Array(32)))
  }

  async importSeed(label: string, seed: Uint8Array): Promise<Account> {
    const a: StoredAccount = { id: bytesToHex(crypto.getRandomValues(new Uint8Array(8))), label, created: Date.now(), servers: [], seed: bytesToHex(seed) }
    await this.mutate((d) => { d.accounts.push(a); d.active ??= a.id })
    return this.accounts().find((x) => x.id === a.id)!
  }

  async rename(id: string, label: string) { await this.mutate(() => { this.find(id).label = label }) }
  async remove(id: string) {
    await this.mutate((d) => {
      d.accounts = d.accounts.filter((a) => a.id !== id)
      if (d.active === id) d.active = d.accounts[0]?.id ?? null
    })
  }
  async switchTo(id: string) { await this.mutate((d) => { this.find(id); d.active = id }) }

  async addServer(id: string, m: Omit<ServerMembership, 'addedAt'>) {
    await this.mutate(() => {
      const a = this.find(id)
      a.servers = a.servers.filter((s) => s.hostPort !== m.hostPort)
      a.servers.push({ ...m, addedAt: Date.now() })
    })
  }
  async removeServer(id: string, hostPort: string) {
    await this.mutate(() => {
      const a = this.find(id)
      a.servers = a.servers.filter((s) => s.hostPort !== hostPort)
    })
  }

  private find(id: string): StoredAccount {
    const a = this.data.accounts.find((x) => x.id === id)
    if (!a) throw new Error('unknown account')
    return a
  }

  /** The key used on one server: a per-server persona key (default, unlinkable) or the account's main key. */
  keyFor(id: string, serverFp: string, mode: IdentityMode): KeyPair {
    const seed = hexToBytes(this.find(id).seed)
    return keyPairFromSeed(mode === 'main' ? seed : derivePersonaSeed(seed, serverFp))
  }

  /** The account seed (main key). Used to derive local encryption keys (DMs); never leaves the device. */
  accountSeed(id: string) { return hexToBytes(this.find(id).seed) }
  seedForTest(id: string) { return this.accountSeed(id) }

  async exportBackup(passphrase: string, kdf: KdfParams = DEFAULT_KDF): Promise<string> {
    if (passphrase.length < 8) throw new Error('Use a passphrase of at least 8 characters.')
    const salt = crypto.getRandomValues(new Uint8Array(16))
    const iv = crypto.getRandomValues(new Uint8Array(12))
    const key = await kdfKey(passphrase, salt, kdf)
    const ct = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, utf8ToBytes(JSON.stringify(this.data))))
    return JSON.stringify({ decibel_backup: 1, kdf: { ...kdf, salt: b64e(salt) }, iv: b64e(iv), ct: b64e(ct) })
  }

  /** Merges accounts from a backup (existing ids are kept). */
  async importBackup(text: string, passphrase: string, kdf?: KdfParams) {
    const b = JSON.parse(text)
    if (b.decibel_backup !== 1) throw new Error('Not a Decibel backup file.')
    const params = kdf ?? { m: b.kdf.m, t: b.kdf.t, p: b.kdf.p }
    if (!(params.m >= 8 && params.m <= 1 << 20 && params.t >= 1 && params.t <= 10 && params.p >= 1 && params.p <= 4)) throw new Error('Backup file has unsupported settings.')
    const key = await kdfKey(passphrase, b64d(b.kdf.salt), params)
    let plain: ArrayBuffer
    try {
      plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: b64d(b.iv) }, key, b64d(b.ct))
    } catch {
      throw new Error('Wrong passphrase, or the backup is damaged.')
    }
    const data: VaultData = JSON.parse(new TextDecoder().decode(plain))
    const valid = (data.accounts ?? []).filter((a) => typeof a.id === 'string' && /^[0-9a-f]{64}$/.test(a.seed) && typeof a.label === 'string' && Array.isArray(a.servers))
    await this.mutate((d) => {
      for (const a of valid) if (!d.accounts.some((x) => x.id === a.id)) d.accounts.push(a)
      d.active ??= data.active
    })
  }
}

async function kdfKey(pass: string, salt: Uint8Array, k: KdfParams): Promise<CryptoKey> {
  const raw = await argon2idAsync(utf8ToBytes(pass), salt, { t: k.t, m: k.m, p: k.p, dkLen: 32 })
  return crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt'])
}

export function memoryStore(): VaultStore {
  let b: Uint8Array | null = null
  return { load: async () => b, save: async (x) => { b = x } }
}
