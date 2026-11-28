// Game activity ("Playing Valheim"): the desktop app runs a Discord-compatible Rich Presence listener
// while sharing is on; games report to it; we pass the newest activity on to the servers the user
// picked. Off by default. Nothing is stored on servers (they only relay it while you're online).
import { app } from './state/app.svelte'
import type { ServerState } from './state/server.svelte'

export interface GameActivity { name: string; details?: string; state?: string; started_at?: number; party?: [number, number] }

const T = () => (globalThis as any).__TAURI__

/** Discord activity JSON -> what we share (tested). */
export function fromDiscord(name: string, a: any): GameActivity | null {
  if (!a || typeof a !== 'object') return null
  const str = (v: unknown, n: number) => (typeof v === 'string' ? v.trim().slice(0, n) : '') || undefined
  let started: number | undefined = Number(a.timestamps?.start) || undefined
  if (started && started < 1e12) started *= 1000 // the old RPC library sends seconds
  const size = a.party?.size
  const party = Array.isArray(size) && size.length === 2 && size.every((n: unknown) => Number.isInteger(n)) && size[0] <= size[1] ? [size[0], size[1]] as [number, number] : undefined
  return { name: (str(a.name, 64) ?? name.slice(0, 64)) || 'a game', details: str(a.details, 128), state: str(a.state, 128), started_at: started, party }
}

/** One line for lists: "Playing Valheim". */
export const activityLine = (a: GameActivity) => `Playing ${a.name}`

class ActivityService {
  /** Newest activity per game connection. */
  private byConn = new Map<number, GameActivity & { at: number }>()
  current = $state<GameActivity | null>(null)
  /** "discord-ipc-0" etc., or an error, while listening. */
  status = $state('')
  private listening = false
  private unlisten: (() => void) | null = null
  private sent = new Map<string, string>()
  private timer: ReturnType<typeof setTimeout> | null = null

  get supported() { return !!T()?.core }
  get sharing() { return !!app.settings.shareActivity }

  /** Called when settings change and at start. */
  async sync() {
    if (!this.supported) return
    if (this.sharing && !this.listening) {
      this.listening = true
      try {
        this.unlisten = await T().event.listen('rpc-activity', (e: { payload: { conn: number; name: string; activity: any } }) => this.onUpdate(e.payload))
        const slot = await T().core.invoke('rpc_start')
        this.status = slot === 'discord-ipc-0' ? 'Listening for games' : `Listening on ${slot}: Discord seems to be running, so most games will report to Discord instead`
      } catch (e: any) { this.status = 'Could not listen for games: ' + (e?.message ?? e); this.listening = false }
    } else if (!this.sharing && this.listening) {
      this.listening = false
      this.unlisten?.(); this.unlisten = null
      await T().core.invoke('rpc_stop').catch(() => {})
      this.byConn.clear(); this.current = null; this.status = ''
    }
    this.push()
  }

  private onUpdate(u: { conn: number; name: string; activity: any }) {
    const a = fromDiscord(u.name, u.activity)
    if (a) this.byConn.set(u.conn, { ...a, at: Date.now() }); else this.byConn.delete(u.conn)
    const newest = [...this.byConn.values()].sort((x, y) => y.at - x.at)[0]
    this.current = newest ? { name: newest.name, details: newest.details, state: newest.state, started_at: newest.started_at, party: newest.party } : null
    this.push()
  }

  /** Servers that get my activity. */
  private allowed(s: ServerState) {
    const pick = app.settings.activityServers
    return this.sharing && (!pick || pick.includes(s.hostPort))
  }

  /** Send the current activity (or none) to every server, at most every 2.5 s, only when it changed. */
  push() {
    if (this.timer) return
    this.timer = setTimeout(() => {
      this.timer = null
      for (const s of app.servers) {
        if (s.status !== 'ready') continue
        const want = this.allowed(s) ? this.current : null
        const key = JSON.stringify(want)
        if (this.sent.get(s.hostPort) === key) continue
        this.sent.set(s.hostPort, key)
        s.conn.request('activity.set', { activity: want }).catch(() => this.sent.delete(s.hostPort))
      }
    }, 2500)
  }

  /** A server (re)connected: it forgot us, send again. */
  resend(s: ServerState) { this.sent.delete(s.hostPort); this.push() }
}

export const activity = new ActivityService()
