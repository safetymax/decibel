// Test double for WebSocket used by conn.test.ts.
export class FakeWS {
  static last: FakeWS | null = null
  readyState = 0
  sent: any[] = []
  onopen: (() => void) | null = null
  onmessage: ((e: { data: string }) => void) | null = null
  onclose: ((e: { code: number; reason: string }) => void) | null = null
  onerror: (() => void) | null = null
  constructor(public url: string) {
    FakeWS.last = this
    queueMicrotask(() => { this.readyState = 1; this.onopen?.() })
  }
  send(s: string) { this.sent.push(JSON.parse(s)) }
  close(code = 1000, reason = '') {
    if (this.readyState === 3) return
    this.readyState = 3
    queueMicrotask(() => this.onclose?.({ code, reason }))
  }
  push(t: string, d: any, id?: number) { this.onmessage?.({ data: JSON.stringify({ t, id, d }) }) }
}
