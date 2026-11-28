// The desktop app's local YouTube relay (desktop/src-tauri/src/ytrelay.rs): a page on 127.0.0.1 that hosts
// the youtube-nocookie player, because YouTube refuses players without a proper Referer ("Error 153") and the
// app's own address (tauri://...) can't give one. Browsers don't need it (null = embed directly).
import { isTauri } from './vault/tauri-store'

let relay: Promise<string | null> | null = null

/** "http://127.0.0.1:<port>" in the desktop app (when its relay runs), else null. */
export function ytRelay(): Promise<string | null> {
  if (!isTauri()) return Promise.resolve(null)
  return (relay ??= (window as any).__TAURI__.core.invoke('yt_relay').then((p: number | null) => (p ? `http://127.0.0.1:${p}` : null), () => null))
}

/** The relay page for a video (autoplay: chat embeds start when clicked; apps start paused). */
export function relayUrl(base: string, id: string, start = 0, autoplay = false): string {
  const q = new URLSearchParams({ v: id })
  if (start > 0) q.set('start', String(Math.floor(start)))
  if (autoplay) q.set('autoplay', '1')
  return `${base}/yt.html?${q}`
}
