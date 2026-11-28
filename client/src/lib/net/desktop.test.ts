import { afterEach, describe, expect, it } from 'vitest'
import { desktopWsFactory, netBase } from './desktop'

type Handler = (e: { payload: any }) => void

/** Minimal stand-in for window.__TAURI__ (core.invoke + event.listen). */
function fakeTauri() {
  const calls: { cmd: string; args: any }[] = []
  const listeners = new Map<string, Handler>()
  ;(globalThis as any).window = globalThis
  ;(globalThis as any).__TAURI__ = {
    core: { invoke: async (cmd: string, args: any) => { calls.push({ cmd, args, listening: [...listeners.keys()] } as any); return null } },
    event: { listen: async (name: string, h: Handler) => { listeners.set(name, h); return () => listeners.delete(name) } },
  }
  const emit = (name: string, payload: any) => listeners.get(name)?.({ payload })
  return { calls, listeners, emit }
}
const tick = () => new Promise((r) => setTimeout(r, 0))

describe('desktop WebSocket shim', () => {
  afterEach(() => { delete (globalThis as any).__TAURI__ })

  it('maps bridge events to WebSocket callbacks', async () => {
    const t = fakeTauri()
    const ws = desktopWsFactory('wss://box:7700/ws', 'FP')
    const seen: string[] = []
    ws.onopen = () => seen.push('open')
    ws.onmessage = (e) => seen.push('msg ' + e.data)
    ws.onclose = (e) => seen.push('close ' + e.code + ' ' + e.reason)
    await tick(); await tick()
    const open = t.calls[0] as any
    const id = open.args.id
    expect(open.cmd).toBe('net_ws_open')
    expect(open.args).toEqual({ id, url: 'wss://box:7700/ws', fp: 'FP' })
    expect(open.listening).toEqual([`net-ws:${id}`]) // listening BEFORE Rust can emit anything
    t.emit(`net-ws:${id}`, { kind: 'open' })
    t.emit(`net-ws:${id}`, { kind: 'message', data: '{"t":"x"}' })
    ws.send('hello')
    await tick()
    expect(t.calls[1]).toMatchObject({ cmd: 'net_ws_send', args: { id, text: 'hello' } })
    t.emit(`net-ws:${id}`, { kind: 'close', code: 4090, reason: 'SEEN' })
    expect(seen).toEqual(['open', 'msg {"t":"x"}', 'close 4090 SEEN'])
    expect(t.listeners.has(`net-ws:${id}`)).toBe(false) // unlistened after close
  })

  it('close() before the bridge opened never opens a socket and reports close once', async () => {
    const t = fakeTauri()
    const ws = desktopWsFactory('wss://box:7700/ws', 'FP')
    const seen: string[] = []
    ws.onclose = (e) => seen.push('close ' + e.code)
    ws.close(1000)
    await tick(); await tick()
    expect(t.calls.map((c) => c.cmd)).toEqual([])
    expect(t.listeners.size).toBe(0)
    expect(seen).toEqual(['close 1000'])
  })

  it('reports a key mismatch from the bridge as a flagged close', async () => {
    const t = fakeTauri()
    const ws = desktopWsFactory('wss://box:7700/ws', 'FP')
    const seen: any[] = []
    ws.onclose = (e) => seen.push(e)
    await tick(); await tick()
    const id = (t.calls[0] as any).args.id
    t.emit(`net-ws:${id}`, { kind: 'fp_mismatch', reason: 'SEEN' })
    expect(seen).toEqual([{ code: 4090, reason: 'SEEN', fpMismatch: true }])
  })

  it('close() while the open command is still running closes after it finished', async () => {
    let finishOpen: () => void = () => {}
    const calls: string[] = []
    ;(globalThis as any).window = globalThis
    ;(globalThis as any).__TAURI__ = {
      core: { invoke: (cmd: string) => { calls.push(cmd); return cmd === 'net_ws_open' ? new Promise<void>((r) => (finishOpen = () => { calls.push('open done'); r() })) : Promise.resolve(null) } },
      event: { listen: async () => () => {} },
    }
    const ws = desktopWsFactory('wss://box:7700/ws', 'FP')
    await tick(); await tick()
    ws.close(1000)
    await tick()
    expect(calls).toEqual(['net_ws_open']) // not yet: Rust hasn't stored the socket
    finishOpen()
    await tick(); await tick()
    expect(calls).toEqual(['net_ws_open', 'open done', 'net_ws_close'])
  })
})

describe('netBase', () => {
  it('uses the dbnet scheme with an encoded host:port and the fingerprint', () => {
    expect(netBase('[::1]:7700', 'AB', 'linux')).toBe('dbnet://localhost/%5B%3A%3A1%5D%3A7700/AB')
    expect(netBase('kim.example:7700', 'AB', 'windows')).toBe('http://dbnet.localhost/kim.example%3A7700/AB')
  })
})

describe('desktopPublicFetch', () => {
  it('turns the bridge answer (2 bytes status + body) into a Response', async () => {
    const { desktopPublicFetch } = await import('./desktop')
    ;(globalThis as any).__TAURI__ = { core: { invoke: async (cmd: string, a: any) => { expect(cmd).toBe('public_get'); expect(a.url).toBe('https://x.example/d.json'); return [0, 200, ...new TextEncoder().encode('{"v":1}')] } } }
    const r = await desktopPublicFetch('https://x.example/d.json')
    expect(r.status).toBe(200)
    expect(await r.json()).toEqual({ v: 1 })
    delete (globalThis as any).__TAURI__
  })
})
