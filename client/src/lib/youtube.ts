// YouTube in chat: the server's preview says a link is a video (oEmbed: title, channel, thumbnail).
// Nothing loads from YouTube until the user presses play; then the privacy-friendlier
// youtube-nocookie.com player opens in place (or the browser, by setting).
import { isTauri } from './vault/tauri-store'

export interface Video { provider: 'youtube'; id: string; start?: number }

const ID = /^[A-Za-z0-9_-]{11}$/

/** The player address for a video (autoplay: it only loads after a click anyway). */
export function embedUrl(v: Video): string {
  if (v.provider !== 'youtube' || !ID.test(v.id)) return ''
  const q = new URLSearchParams({ autoplay: '1', rel: '0', modestbranding: '1' })
  if (v.start && v.start > 0) q.set('start', String(Math.floor(v.start)))
  return `https://www.youtube-nocookie.com/embed/${v.id}?${q}`
}

/** Where videos play by default: in Decibel, except the Linux app (its webview has no video codecs). */
export function defaultYouTubeMode(): 'here' | 'browser' {
  const linuxApp = isTauri() && typeof navigator !== 'undefined' && /Linux/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent)
  return linuxApp ? 'browser' : 'here'
}
