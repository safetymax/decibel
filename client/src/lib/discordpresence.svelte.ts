// "Show Decibel in Discord" (opt-in, desktop app): Decibel's own activity in the local Discord app,
// e.g. "In a voice channel" with a timer. Only the Discord app on this computer hears it (local IPC
// through the desktop app); Decibel itself sends nothing to Discord. Server and channel names only
// when the user turns that on.
import { app } from './state/app.svelte'
import { voice } from './voice/voice.svelte'

const T = () => (globalThis as any).__TAURI__

/** Decibel's Discord application (Rich Presence needs one; its "decibel" art asset is the logo). */
export const DISCORD_APP_ID = ''

class DiscordPresence {
  /** Plain words for Settings: what Discord shows right now, or why nothing. */
  status = $state('')
  private last = ''
  private timer: ReturnType<typeof setTimeout> | null = null
  private since = Date.now()
  private voiceSince = 0
  private lastVoiceKey = ''

  get supported() { return !!T()?.core }
  get configured() { return !!DISCORD_APP_ID }

  /** What to show (null = nothing). Pure, so it can be tested. */
  activity(): Record<string, unknown> | null {
    const s = app.settings
    if (!s.discordPresence) return null
    const inVoice = voice.status === 'connected' && !!voice.server && s.discordShowVoice !== false
    const assets = { large_image: 'decibel', large_text: 'Decibel: your own place to talk with friends' }
    if (inVoice) {
      const srv = voice.server!
      const ch = srv.channels.find((c) => c.id === voice.channelId)
      const n = (srv.voice[voice.channelId] ?? []).length
      const key = srv.hostPort + ':' + voice.channelId
      if (key !== this.lastVoiceKey) { this.lastVoiceKey = key; this.voiceSince = Date.now() }
      return {
        details: s.discordShowServer && ch ? `In ${ch.name}` : 'In a voice channel',
        state: s.discordShowServer ? `on ${srv.server.name}` : 'on Decibel',
        ...(n > 0 ? { party: { size: [n, Math.max(n, srv.channels.find((c) => c.id === voice.channelId)?.user_limit || n)] } } : {}),
        timestamps: { start: Math.floor(this.voiceSince / 1000) },
        assets,
      }
    }
    this.lastVoiceKey = ''
    return { details: 'Using Decibel', timestamps: { start: Math.floor(this.since / 1000) }, assets }
  }

  /** Watch settings + voice and keep Discord up to date (debounced; Discord allows ~5 updates / 20 s). */
  init() {
    if (!this.supported) return
    $effect.root(() => {
      $effect(() => {
        const a = this.activity()
        const key = JSON.stringify(a)
        if (key === this.last) return
        if (this.timer) clearTimeout(this.timer)
        this.timer = setTimeout(() => this.push(a, key), 1500)
      })
    })
  }

  private async push(a: Record<string, unknown> | null, key: string) {
    if (!this.configured) { this.status = 'Not available in this build yet.'; return }
    try {
      await T().core.invoke('discord_presence', { clientId: DISCORD_APP_ID, activity: a })
      this.last = key
      this.status = a ? 'Discord shows: ' + [a.details, a.state].filter(Boolean).join(' ') : ''
    } catch (e) {
      this.status = a ? "Discord isn't running (or doesn't allow activity). Decibel tries again in a minute." : ''
      if (a) this.timer = setTimeout(() => this.push(this.activity(), JSON.stringify(this.activity())), 60_000)
    }
  }
}

export const discordPresence = new DiscordPresence()
