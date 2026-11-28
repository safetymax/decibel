// Desktop: keep the voice overlay window (src-tauri/src/overlay.rs) in sync with my voice channel.
// Shown while I'm in voice and the overlay is on (Settings > Voice > Overlay for games).
import { voice } from '../voice/voice.svelte'

const T = () => (globalThis as any).__TAURI__
const PALETTE = ['#ff8f7e', '#f3d67a', '#9db7d5', '#8fd1b0', '#c9a8f0', '#f0a8c8']

export type OverlayPerson = { name: string; initial: string; color: string; speaking: boolean; muted: boolean; deafened: boolean; me: boolean; net?: string }

/** Overlay rows from the voice state (pure: tested). Speakers first is NOT done on purpose: rows stay
 *  in a stable order so names don't jump around while people talk. */
export function overlayPeople(parts: { token: string; speaking: boolean; muted: boolean; deafened: boolean; server_muted: boolean; server_deafened: boolean; net?: string }[], name: (t: string) => string, color: (t: string) => string, me: string): OverlayPerson[] {
  return parts.map((p) => {
    const n = name(p.token) || 'Someone'
    let h = 0
    for (const ch of p.token) h = (h * 31 + ch.charCodeAt(0)) >>> 0
    return {
      name: n, initial: [...n.trim()][0]?.toUpperCase() ?? '?', color: color(p.token) || PALETTE[h % PALETTE.length],
      speaking: p.speaking, muted: p.muted || p.server_muted, deafened: p.deafened || p.server_deafened, me: p.token === me, ...(p.net ? { net: p.net } : {}),
    }
  })
}

export function initOverlay() {
  if (!T()?.core) return
  let shown = false
  let last = ''
  let corner = ''
  $effect.root(() => {
    $effect(() => {
      const on = !!voice.settings.overlay && voice.status === 'connected' && !!voice.server
      const want = voice.settings.overlayCorner ?? 'top-right'
      if (on && (!shown || corner !== want)) { shown = true; corner = want; last = ''; T().core.invoke('overlay_show', { corner: want }).catch(() => {}) }
      if (!on && shown) { shown = false; T().core.invoke('overlay_hide').catch(() => {}) }
      if (!on) return
      const s = voice.server!
      const parts = s.voice[voice.channelId!] ?? []
      const state = {
        channel: s.channels.find((c) => c.id === voice.channelId)?.name ?? 'Voice',
        people: overlayPeople(parts, (t) => s.displayName(t), (t) => s.roleColor(t) || '', s.token),
      }
      const key = JSON.stringify(state)
      if (key === last) return
      last = key
      T().core.invoke('overlay_update', { state }).catch(() => {})
    })
  })
}
