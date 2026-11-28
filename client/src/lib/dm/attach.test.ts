import { describe, expect, it } from 'vitest'
import { cleanRefs, openFile, sealFile } from './attach'

describe('DM attachments', () => {
  it('seal/open round trip', async () => {
    const data = new TextEncoder().encode('hello attachment')
    const s = await sealFile(data)
    expect(s.cipher.length).toBe(data.length + 16)
    expect(new TextDecoder().decode(await openFile(s.cipher, s))).toBe('hello attachment')
  })
  it('a changed blob or wrong hash is refused', async () => {
    const s = await sealFile(new Uint8Array([1, 2, 3]))
    const bad = s.cipher.slice(); bad[0] ^= 1
    await expect(openFile(bad, s)).rejects.toThrow()
    await expect(openFile(s.cipher, { ...s, sha: 'x' })).rejects.toThrow('hash')
  })
  it('cleanRefs drops junk and path separators', () => {
    const ok = { name: '../a/b.png', mime: 'image/png', size: 3, sha: 'abc', blob: { host: 'h:1', fp: 'F', id: 'i' }, key: 'k', iv: 'v' }
    const r = cleanRefs([ok, { ...ok, size: -1 }, null, { ...ok, blob: null }, 'x'])
    expect(r).toHaveLength(1)
    expect(r[0].name).toBe('.._a_b.png')
    expect(cleanRefs('nope')).toEqual([])
  })
  it('keeps the voice flag only on WAV files', () => {
    const ok = { name: 'Voice message.wav', mime: 'audio/wav', size: 3, sha: 'abc', blob: { host: 'h:1', fp: 'F', id: 'i' }, key: 'k', iv: 'v', kind: 'voice' }
    expect(cleanRefs([ok])[0].kind).toBe('voice')
    expect(cleanRefs([{ ...ok, mime: 'image/png' }])[0].kind).toBeUndefined()
    expect(cleanRefs([{ ...ok, kind: 'evil' }])[0].kind).toBeUndefined()
  })
})
