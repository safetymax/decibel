import { afterEach, describe, expect, it } from 'vitest'
import { fpMismatchFromBody, openExternal } from './external'

describe('fpMismatchFromBody', () => {
  it('reads the fingerprint the bridge saw', () => {
    expect(fpMismatchFromBody('fp_mismatch:0123456789ABCDEF0123456789ABCDEF')).toBe('0123456789ABCDEF0123456789ABCDEF')
    expect(fpMismatchFromBody('connection refused')).toBeNull()
    expect(fpMismatchFromBody('fp_mismatch:short')).toBeNull()
  })
})

describe('openExternal', () => {
  afterEach(() => { delete (globalThis as any).__TAURI__ })
  it('in the desktop app hands web links to the system browser', () => {
    const calls: any[] = []
    ;(globalThis as any).window = globalThis
    ;(globalThis as any).__TAURI__ = { core: { invoke: async (c: string, a: any) => calls.push([c, a]) } }
    expect(openExternal('https://example.com/a')).toBe(true)
    expect(calls).toEqual([['open_external', { url: 'https://example.com/a' }]])
  })
  it('refuses other schemes and does nothing in a browser', () => {
    ;(globalThis as any).window = globalThis
    ;(globalThis as any).__TAURI__ = { core: { invoke: async () => { throw new Error('should not be called') } } }
    expect(openExternal('javascript:alert(1)')).toBe(true) // handled: blocked
    delete (globalThis as any).__TAURI__
    expect(openExternal('https://example.com')).toBe(false) // browser: let the link work normally
  })
})
