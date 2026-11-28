// Desktop app: keep the system tray in sync with voice (icon + menu), and handle its menu actions.
import { voice } from '../voice/voice.svelte'
import { app } from '../state/app.svelte'
import { badgeCount } from '../badge'

const T = () => (globalThis as any).__TAURI__

export function initTray() {
  if (!T()?.core) return
  T().event.listen('tray-action', (e: { payload: string }) => {
    if (e.payload === 'mute') voice.toggleMute()
    else if (e.payload === 'deafen') voice.toggleDeafen()
    else if (e.payload === 'leave') voice.leave()
  })
  // Quit: leave voice properly first (else the server keeps us "in voice" for its reconnect grace).
  T().event.listen('app-quit', async () => {
    if (voice.status !== 'idle') await Promise.race([voice.leave(true), new Promise((r) => setTimeout(r, 1000))]).catch(() => {})
    T().core.invoke('app_exit_now').catch(() => {})
  })
  T().core.invoke('tray_set_close_to_tray', { on: app.settings.closeToTray !== false }).catch(() => {})
  let last = ''
  let lastAt = 0
  let pending: ReturnType<typeof setTimeout> | null = null
  const push = () => {
    const inVoice = voice.status !== 'idle'
    const state = voice.deafened ? 'deafened' : voice.muted ? 'muted' : !inVoice ? 'idle' : voice.transmitting ? 'talking' : 'voice'
    const ch = voice.server?.channels.find((c) => c.id === voice.channelId)?.name
    const tooltip = inVoice ? `Decibel: ${ch ?? 'voice'} on ${voice.server?.server.name ?? ''}${voice.muted ? ' (muted)' : ''}` : voice.muted ? 'Decibel (muted)' : 'Decibel'
    const key = [state, tooltip, inVoice, voice.muted, voice.deafened].join('|')
    if (key === last) return
    // At most ~3 changes a second: the talking badge follows speech, but never flickers.
    const wait = 300 - (Date.now() - lastAt)
    if (wait > 0) { if (!pending) pending = setTimeout(() => { pending = null; push() }, wait); return }
    last = key
    lastAt = Date.now()
    T().core.invoke('tray_set_state', { state, tooltip, inVoice, muted: voice.muted, deafened: voice.deafened }).catch(() => {})
  }
  // Unread number on the app icon (Dev News wish #2); sent only when it changes.
  let lastCount = -1
  $effect.root(() => {
    $effect(() => { voice.status; voice.muted; voice.deafened; voice.transmitting; voice.channelId; push() })
    $effect(() => {
      const n = badgeCount(app.servers, app.dm, app.settings.iconBadge ?? 'mentions', (s: any, id) => app.notifyLevel(s, id) === 'none')
      if (n === lastCount) return
      lastCount = n
      T().core.invoke('tray_set_badge', { count: n }).catch(() => {})
    })
  })
}
