import { describe, expect, it } from 'vitest'
import { command, playerUrl, readMessage, sharedPosition, shouldSeek, validId } from './ytctl'

const blank = { state: 'idle' as const, time: 0, duration: 0, video: '' }

describe('ytctl', () => {
  it('builds the nocookie player address with the JS API and refuses bad ids', () => {
    expect(playerUrl('jNQXAC9IVRw', 'http://127.0.0.1:5420')).toBe('https://www.youtube-nocookie.com/embed/jNQXAC9IVRw?enablejsapi=1&rel=0&modestbranding=1&playsinline=1&origin=http%3A%2F%2F127.0.0.1%3A5420')
    expect(playerUrl('bad"id', 'x')).toBe('')
    expect(validId('jNQXAC9IVRw')).toBe(true)
    expect(validId('short')).toBe(false)
  })
  it('encodes commands', () => {
    expect(JSON.parse(command('seekTo', [12, true]))).toEqual({ event: 'command', func: 'seekTo', args: [12, true] })
  })
  it('reads player messages', () => {
    expect(readMessage('{"event":"onReady"}', blank)?.ready).toBe(true)
    const r = readMessage(JSON.stringify({ event: 'infoDelivery', info: { playerState: 1, currentTime: 9.5, duration: 19, videoData: { video_id: 'jNQXAC9IVRw' } } }), blank)
    expect(r?.info).toEqual({ state: 'playing', time: 9.5, duration: 19, video: 'jNQXAC9IVRw' })
    expect(readMessage('{"event":"onStateChange","info":0}', blank)?.info.state).toBe('ended')
    expect(readMessage('{"event":"onError","info":150}', blank)?.error).toBe(150)
    expect(readMessage('not json', blank)).toBeNull()
    expect(readMessage({ event: 'x' }, blank)).toBeNull()
  })
  it('computes the shared position and when to jump', () => {
    expect(sharedPosition(10, true, 1000, 4000)).toBe(13)
    expect(sharedPosition(10, false, 1000, 4000)).toBe(10)
    expect(sharedPosition(10, true, 5000, 4000)).toBe(10) // server clock behind: never go back
    expect(shouldSeek(13.4, 13)).toBe(false)
    expect(shouldSeek(15, 13)).toBe(true)
  })
})

import { clampVolume, volumeCommands } from './ytctl'
describe('volume', () => {
  it('clamps and rounds', () => {
    expect(clampVolume(140)).toBe(100); expect(clampVolume(-3)).toBe(0); expect(clampVolume(33.6)).toBe(34); expect(clampVolume('x')).toBe(100)
  })
  it('sends setVolume then mute/unMute', () => {
    expect(volumeCommands(40, false).map((m) => JSON.parse(m).func)).toEqual(['setVolume', 'unMute'])
    expect(volumeCommands(40, true).map((m) => JSON.parse(m).func)).toEqual(['setVolume', 'mute'])
    expect(JSON.parse(volumeCommands(0, false)[1]).func).toBe('mute')
  })
  it('reads volume from the player', () => {
    const r = readMessage(JSON.stringify({ event: 'infoDelivery', info: { volume: 55, muted: true } }), { state: 'idle', time: 0, duration: 0, video: '' })
    expect(r?.info.volume).toBe(55); expect(r?.info.muted).toBe(true)
  })
})
