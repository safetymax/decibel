import { afterEach, describe, expect, it } from 'vitest'
import { onDeepLink } from './tauri-store'

const tick = () => new Promise((r) => setTimeout(r, 0))

describe('onDeepLink', () => {
  afterEach(() => { delete (globalThis as any).__TAURI__ })

  it('delivers the invite the app was started with, then live ones', async () => {
    let live: ((e: { payload: string }) => void) | null = null
    ;(globalThis as any).window = globalThis
    ;(globalThis as any).__TAURI__ = {
      core: { invoke: async (cmd: string) => (cmd === 'startup_invites' ? ['decibel://a:7700/?fp=X&i=1'] : null) },
      event: { listen: async (_n: string, h: any) => { live = h; return () => {} } },
    }
    const got: string[] = []
    onDeepLink((u) => got.push(u))
    await tick(); await tick()
    live!({ payload: 'decibel://b:7700/?fp=Y&i=2' })
    expect(got).toEqual(['decibel://a:7700/?fp=X&i=1', 'decibel://b:7700/?fp=Y&i=2'])
  })
})
