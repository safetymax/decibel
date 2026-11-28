import { describe, expect, it, vi } from 'vitest'
import { NativeScreenEngine } from './screen-native'

function fakeTauri() {
  const calls: [string, any][] = []
  const listeners: Record<string, (e: any) => void> = {}
  class Channel { onmessage: ((m: any) => void) | null = null }
  ;(globalThis as any).__TAURI__ = {
    core: { Channel, invoke: vi.fn(async (cmd: string, args?: any) => { calls.push([cmd, args]); return cmd === 'screen_watch_stats' ? { width: 1280, height: 720, shown_fps: 24 } : 'answer-sdp' }) },
    event: { listen: async (name: string, fn: (e: any) => void) => { listeners[name] = fn; return () => delete listeners[name] } },
  }
  return { calls, listeners }
}

describe('NativeScreenEngine', () => {
  it('announces streams, draws frames on the canvas and acks each one', async () => {
    const { calls, listeners } = fakeTauri()
    const drawn: number[] = []
    ;(globalThis as any).createImageBitmap = async () => ({ close() {} })
    ;(globalThis as any).ResizeObserver = class { observe() {} disconnect() {} }
    const eng = new NativeScreenEngine()
    await new Promise((r) => setTimeout(r, 0))
    expect(eng.canShare).toBe(true)
    expect(await eng.answerWatch('offer')).toBe('answer-sdp')
    const views: any[] = []
    eng.onStream((t, v) => views.push([t, v]))
    listeners['screen-stream']({ payload: { token: 'alice', on: true } })
    expect(views[0][0]).toBe('alice')
    const canvas: any = { width: 0, height: 0, getContext: () => ({ drawImage: () => drawn.push(1) }), getBoundingClientRect: () => ({ width: 640, height: 360 }) }
    const detach = views[0][1].attach(canvas)
    const view = calls.find(([c]) => c === 'screen_view')!
    expect(view[1]).toMatchObject({ token: 'alice', maxW: 640, maxH: 360 })
    // One frame: 640x360 header + fake JPEG bytes.
    const frame = new Uint8Array([128, 2, 104, 1, 0xff, 0xd8, 0xff, 0xd9])
    await view[1].channel.onmessage(frame.buffer)
    expect(drawn.length).toBe(1)
    expect([canvas.width, canvas.height]).toEqual([640, 360])
    expect(calls.some(([c, a]) => c === 'screen_ack' && a.token === 'alice')).toBe(true)
    expect(await eng.watchStats('alice')).toEqual({ width: 1280, height: 720, fps: 24 })
    detach()
    expect(calls.some(([c]) => c === 'screen_unview')).toBe(true)
    listeners['screen-stream']({ payload: { token: 'alice', on: false } })
    expect(views[1]).toEqual(['alice', null])
  })

  it('shares the chosen source natively with the quality, previews and reports the end', async () => {
    const { calls, listeners } = fakeTauri()
    ;(globalThis as any).ResizeObserver = class { observe() {} disconnect() {} }
    const eng = new NativeScreenEngine()
    await new Promise((r) => setTimeout(r, 0))
    let ended = 0
    eng.onShareEnded(() => ended++)
    eng.native.source = { kind: 'window', id: 7 }
    expect(await eng.share('offer', '720p30', 2000)).toBe('answer-sdp')
    const start = calls.find(([c]) => c === 'share_start')!
    expect(start[1]).toMatchObject({ source: { kind: 'window', id: 7 }, quality: { width: 1280, height: 720, fps: 30, kbps: 2000 }, offer: 'offer' })
    const view = eng.localView()!
    expect(view.kind).toBe('canvas')
    const canvas: any = { width: 0, height: 0, getContext: () => ({ drawImage() {} }), getBoundingClientRect: () => ({ width: 320, height: 180 }) }
    const detach = (view as any).attach(canvas)
    expect(calls.some(([c, a]) => c === 'share_preview' && a.maxW === 320)).toBe(true)
    detach()
    listeners['screen-share-ended']({ payload: 'The shared window or screen went away.' })
    expect(ended).toBe(1)
    expect(eng.native.endedWhy).toContain('went away')
    expect(eng.localView()).toBeNull()
    // No source chosen = the system picker (portal).
    eng.native.source = null
    await eng.share('offer2', '1080p60', 20000)
    expect(calls.filter(([c]) => c === 'share_start')[1][1].source).toEqual({ kind: 'portal' })
  })
})
