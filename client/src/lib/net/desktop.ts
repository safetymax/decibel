// Desktop app only: server connections go through the Rust side, which trusts a server by the
// fingerprint in its invite (self-signed certificates work there; a webview would reject them).

const T = () => (globalThis as any).__TAURI__

/** The parts of WebSocket that Connection uses. */
export interface WebSocketLike {
  onopen: (() => void) | null
  onmessage: ((e: { data: string }) => void) | null
  /** fpMismatch: the bridge saw another server key than the invite's (reason = seen fingerprint). */
  onclose: ((e: { code: number; reason: string; fpMismatch?: boolean }) => void) | null
  onerror: (() => void) | null
  send(text: string): void
  close(code?: number): void
}

interface BridgeEvent { kind: 'open' | 'message' | 'close' | 'fp_mismatch'; data?: string; code?: number; reason?: string }

/** A WebSocket whose connection lives in Rust (commands net_ws_*, events net-ws:<id>). */
export function desktopWsFactory(url: string, fp: string): WebSocketLike {
  // The id is chosen here so the listener exists before Rust can emit the first event.
  const id = Math.floor(Math.random() * 2 ** 52) + 1
  let opened = false
  let openDone: Promise<unknown> = Promise.resolve()
  let closed = false
  let unlisten: (() => void) | null = null
  const queue: string[] = []
  const finish = (code: number, reason: string, fpMismatch = false) => {
    if (closed) return
    closed = true
    unlisten?.()
    unlisten = null
    ws.onclose?.(fpMismatch ? { code, reason, fpMismatch } : { code, reason })
  }
  const ws: WebSocketLike = {
    onopen: null, onmessage: null, onclose: null, onerror: null,
    send(text) {
      if (closed) return
      if (!opened) queue.push(text)
      else T().core.invoke('net_ws_send', { id, text })
    },
    close(code = 1000) {
      if (closed) return
      // Wait for the open command: before it returns, Rust hasn't stored the socket to close.
      if (opened) openDone.then(() => T().core.invoke('net_ws_close', { id, code }))
      finish(code, '')
    },
  }
  ;(async () => {
    const un = await T().event.listen(`net-ws:${id}`, (e: { payload: BridgeEvent }) => {
      if (closed) return
      const p = e.payload
      if (p.kind === 'open') { ws.onopen?.(); for (const q of queue.splice(0)) T().core.invoke('net_ws_send', { id, text: q }) }
      else if (p.kind === 'message') ws.onmessage?.({ data: p.data ?? '' })
      else if (p.kind === 'fp_mismatch') finish(4090, p.reason ?? '', true)
      else finish(p.code ?? 1006, p.reason ?? '')
    })
    if (closed) { un(); return }
    unlisten = un
    opened = true
    openDone = T().core.invoke('net_ws_open', { id, url, fp })
    await openDone
  })().catch(() => finish(1006, 'bridge unavailable'))
  return ws
}

/** Base URL for HTTP to a server through the desktop bridge (the Rust `dbnet` scheme). */
export function netBase(hostPort: string, fp: string, platform: 'windows' | 'linux' = defaultPlatform()): string {
  const root = platform === 'windows' ? 'http://dbnet.localhost' : 'dbnet://localhost'
  return `${root}/${encodeURIComponent(hostPort)}/${fp}`
}

function defaultPlatform(): 'windows' | 'linux' {
  return typeof navigator !== 'undefined' && /Windows/i.test(navigator.userAgent) ? 'windows' : 'linux'
}

/** POST a body (e.g. FormData with a file) through the Rust side as raw bytes (command net_http). */
export async function desktopPost(hostPort: string, fp: string, path: string, auth: string, body: FormData | Blob) {
  const r = new Response(body)
  const bytes = new Uint8Array(await r.arrayBuffer())
  // Our own header names: Tauri's IPC overwrites Content-Type (that lost the multipart boundary).
  const headers = uploadHeaders(hostPort, fp, path, auth, r.headers.get('content-type'))
  const out = new Uint8Array(await T().core.invoke('net_http', bytes, { headers }))
  const status = (out[0] << 8) | out[1]
  const text = new TextDecoder().decode(out.subarray(2))
  let json: any
  try { json = JSON.parse(text) } catch { json = { code: 'http_' + status, msg: text.slice(0, 200) } }
  return { ok: status >= 200 && status < 300, status, json }
}

export function uploadHeaders(hostPort: string, fp: string, path: string, auth: string, contentType: string | null): Record<string, string> {
  const h: Record<string, string> = { 'x-db-host': hostPort, 'x-db-fp': fp, 'x-db-path': path, 'x-db-auth': auth }
  if (contentType) h['x-db-ct'] = contentType
  return h
}

/** Save bytes this device already has: Downloads in the desktop app, a normal download in the browser.
 *  Returns the saved path (desktop) or null. */
export async function saveLocal(name: string, mime: string, bytes: Uint8Array): Promise<string | null> {
  if (T()?.core) return T().core.invoke('save_bytes', bytes, { headers: { 'x-db-name': encodeURIComponent(name) } })
  const url = URL.createObjectURL(new Blob([bytes as BlobPart], { type: mime }))
  const a = document.createElement('a')
  a.href = url; a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
  return null
}

/** Desktop app: fetch a public https document through Rust (the app's content policy keeps the webview
 *  to Decibel servers). Same shape as fetch for what lib/directory needs. */
export async function desktopPublicFetch(url: string | URL | Request): Promise<Response> {
  const out = new Uint8Array(await T().core.invoke('public_get', { url: String(url) }))
  const status = (out[0] << 8) | out[1]
  const ok = status >= 200 && status <= 599 && ![204, 205, 304].includes(status)
  return new Response(ok ? out.slice(2) : null, { status: ok ? status : 502 })
}
