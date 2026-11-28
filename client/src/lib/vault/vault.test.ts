import 'fake-indexeddb/auto'
import { describe, expect, it } from 'vitest'
import { bytesToHex, hexToBytes } from '@noble/hashes/utils.js'
import { ed25519 } from '@noble/curves/ed25519.js'
import identVec from '../../../../shared/vectors/ident.json'
import { Vault, memoryStore } from './vault'
import { idbStore } from './idb-store'

const fast = { m: 256, t: 1, p: 1 }

describe('Vault', () => {
  it('create, switch, persist', async () => {
    const store = memoryStore()
    const v = await Vault.open(store)
    const a = await v.create('Main')
    const b = await v.create('Alt')
    expect(v.accounts().map((x) => x.label)).toEqual(['Main', 'Alt'])
    await v.switchTo(a.id)
    expect(v.activeId).toBe(a.id)
    const v2 = await Vault.open(store)
    expect(v2.accounts().length).toBe(2)
    expect(v2.activeId).toBe(a.id)
    await v2.remove(b.id)
    expect((await Vault.open(store)).accounts().length).toBe(1)
  })

  it('two tabs do not overwrite each other', async () => {
    const store = memoryStore()
    const tabA = await Vault.open(store)
    const tabB = await Vault.open(store) // opened before A's change: stale
    const a = await tabA.create('From A')
    const b = await tabB.create('From B')
    await tabB.addServer(b.id, { hostPort: 'x:1', fp: 'F'.repeat(32), mode: 'persona' })
    const fresh = await Vault.open(store)
    expect(fresh.accounts().map((x) => x.label).sort()).toEqual(['From A', 'From B'])
    expect(bytesToHex(fresh.seedForTest(a.id))).toBe(bytesToHex(tabA.seedForTest(a.id)))
  })

  it('persona keys differ per server and match ident vectors', async () => {
    const v = await Vault.open(memoryStore())
    const p = identVec.persona
    const acc = await v.importSeed('Vec', hexToBytes(p.master_seed))
    const k = v.keyFor(acc.id, p.server_fp, 'persona')
    expect(bytesToHex(k.pub)).toBe(p.persona_pub)
    const other = v.keyFor(acc.id, 'A'.repeat(32), 'persona')
    expect(bytesToHex(other.pub)).not.toBe(p.persona_pub)
    const main = v.keyFor(acc.id, p.server_fp, 'main')
    expect(bytesToHex(main.pub)).toBe(bytesToHex(ed25519.getPublicKey(hexToBytes(p.master_seed))))
  })

  it('export and import backup round trip', async () => {
    const v = await Vault.open(memoryStore())
    const a = await v.create('Main')
    const blob = await v.exportBackup('correct horse', fast)
    const v2 = await Vault.open(memoryStore())
    await expect(v2.importBackup(blob, 'wrong', fast)).rejects.toThrow()
    await v2.importBackup(blob, 'correct horse', fast)
    expect(bytesToHex(v2.keyFor(a.id, 'X'.repeat(32), 'main').pub)).toBe(bytesToHex(v.keyFor(a.id, 'X'.repeat(32), 'main').pub))
  })

  it('idb store encrypts at rest', async () => {
    const s = idbStore('decibel-test-' + Math.random())
    const v = await Vault.open(s)
    const acc = await v.create('Main')
    const raw = await s.rawForTest()
    const seedHex = bytesToHex(v.seedForTest(acc.id))
    expect(raw).not.toBeNull()
    expect(bytesToHex(raw!)).not.toContain(seedHex.slice(0, 16))
    const v2 = await Vault.open(s)
    expect(v2.accounts()[0].id).toBe(acc.id)
  })
})
