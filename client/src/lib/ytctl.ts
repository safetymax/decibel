// Drives a youtube-nocookie player iframe with YouTube's documented iframe postMessage protocol (no YouTube
// script runs in the client). Used by AppPlayer for apps that may play YouTube (bridge player.*).
export const YT_ORIGIN = 'https://www.youtube-nocookie.com'
const ID = /^[A-Za-z0-9_-]{11}$/

export type PlayerState = 'idle' | 'playing' | 'paused' | 'buffering' | 'ended' | 'cued'
export interface PlayerInfo { state: PlayerState; time: number; duration: number; video: string; /** 0-100, as the player reports it. */ volume?: number; muted?: boolean }

export const validId = (id: unknown): id is string => typeof id === 'string' && ID.test(id)

/** The embed address: JS API on, no autoplay (the app decides), no related videos from other channels. */
export function playerUrl(id: string, origin: string): string {
  if (!validId(id)) return ''
  const q = new URLSearchParams({ enablejsapi: '1', rel: '0', modestbranding: '1', playsinline: '1', origin })
  return `${YT_ORIGIN}/embed/${id}?${q}`
}

/** A command message for the player (playVideo, pauseVideo, seekTo, loadVideoById, ...). */
export function command(func: string, args: unknown[] = []): string {
  return JSON.stringify({ event: 'command', func, args })
}
export const LISTEN = JSON.stringify({ event: 'listening', id: 1, channel: 'widget' })

const STATES: Record<number, PlayerState> = { [-1]: 'idle', 0: 'ended', 1: 'playing', 2: 'paused', 3: 'buffering', 5: 'cued' }

/** Folds one message from the player into the info we keep; returns null for messages that aren't the player's. */
export function readMessage(raw: unknown, prev: PlayerInfo): { info: PlayerInfo; ready?: boolean; error?: number } | null {
  if (typeof raw !== 'string') return null
  let m: any
  try { m = JSON.parse(raw) } catch { return null }
  if (!m || typeof m.event !== 'string') return null
  const info = { ...prev }
  if (m.event === 'onReady') return { info, ready: true }
  if (m.event === 'onError') return { info, error: Number(m.info) || 0 }
  if (m.event === 'onStateChange' && typeof m.info === 'number') { info.state = STATES[m.info] ?? info.state; return { info } }
  if (m.event === 'infoDelivery' && m.info && typeof m.info === 'object') {
    const i = m.info
    if (typeof i.playerState === 'number') info.state = STATES[i.playerState] ?? info.state
    if (typeof i.currentTime === 'number' && isFinite(i.currentTime)) info.time = i.currentTime
    if (typeof i.duration === 'number' && isFinite(i.duration) && i.duration > 0) info.duration = i.duration
    if (i.videoData && typeof i.videoData.video_id === 'string') info.video = i.videoData.video_id
    if (typeof i.volume === 'number' && isFinite(i.volume)) info.volume = clampVolume(i.volume)
    if (typeof i.muted === 'boolean') info.muted = i.muted
    return { info }
  }
  return null
}

/** Where shared playback is now: the position saved at `at` (server ms) plus the time since, if playing. */
export function sharedPosition(pos: number, playing: boolean, at: number, serverNow: number): number {
  return playing ? pos + Math.max(0, serverNow - at) / 1000 : pos
}

/** Whether the local player is far enough off the shared position to jump (small drift is left alone). */
export function shouldSeek(local: number, shared: number, tolerance = 1.5): boolean {
  return Math.abs(local - shared) > tolerance
}

/** A volume for the player: a whole number from 0 to 100 (default 100). */
export function clampVolume(v: unknown): number {
  const n = Number(v)
  return isFinite(n) ? Math.round(Math.min(100, Math.max(0, n))) : 100
}

/** The commands that set the player to this volume (muted at 0 or when muted). */
export function volumeCommands(volume: number, muted: boolean): string[] {
  const v = clampVolume(volume)
  return [command('setVolume', [v]), command(muted || v === 0 ? 'mute' : 'unMute')]
}
