// Signed messages (docs/superpowers/specs/2026-11-27-message-signing-design.md; Go: server/internal/msgsig).
// My client signs what I write; every client checks what others wrote, so a host can't change a message
// or post one "from" a member without a warning showing.
import { sign, verify, type KeyPair } from './crypto/keys'
import { parseAccountToken } from './crypto/ident'

export interface SigFields {
  edit?: boolean
  fp: string
  channel: number
  thread?: number | null
  nonce: string
  at: number
  replyTo?: number | null
  hashes?: string[]
  body: string
}

const enc = new TextEncoder()

export function payload(f: SigFields): Uint8Array {
  const hs = (f.hashes ?? []).map((h) => h.toLowerCase()).sort()
  return enc.encode([f.edit ? 'decibel-msg-edit-v1' : 'decibel-msg-v1', f.fp, f.channel, f.thread ?? 0, f.nonce, f.at, f.replyTo ?? 0, hs.join(','), f.body].join('\n'))
}

const b64u = (b: Uint8Array) => btoa(String.fromCharCode(...b)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
const unb64u = (s: string) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))

export function newNonce(): string {
  return [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('')
}

/** The stored form "<nonce>.<at>.<signature>" for these fields. */
export function signFields(k: KeyPair, f: SigFields): string {
  return `${f.nonce}.${f.at}.${b64u(sign(k, payload(f)))}`
}

/** True when sig (stored form) is the writer's (account token) signature over f (nonce/at come from sig). */
export function checkSig(author: string, sig: string, f: Omit<SigFields, 'nonce' | 'at'>): boolean {
  const p = sig.split('.')
  if (p.length !== 3 || !/^[0-9a-f]{32}$/.test(p[0]) || !/^[1-9]\d*$/.test(p[1])) return false
  try {
    const s = unb64u(p[2])
    if (s.length !== 64) return false
    return verify(parseAccountToken(author), payload({ ...f, nonce: p[0], at: Number(p[1]) }), s)
  } catch { return false }
}

/** The text exactly as the server will store it (store.NormalizeBody + gateEveryone). */
export function serverBody(body: string, canMentionEveryone: boolean): string {
  const b = body.replace(/[ \t\r\n]+$/, '')
  return canMentionEveryone ? b : b.replaceAll('<@everyone>', '@everyone').replaceAll('<@here>', '@here')
}

/** What a message shows about its signature. 'none' = nothing to say (bots, webhooks, old messages). */
export type SigState = 'ok' | 'bad' | 'unsigned' | 'none'

export interface SignedMessage {
  id: number; channel_id: number; author: string; body: string; reply_to: number | null; edited_at: number; created_at: number
  thread_id?: number | null; attachments: { hash: string }[]; sig?: string; webhook?: string; origin?: string
}

/**
 * The state of one message. `signerSince`: when this author's first signed message here was written
 * (0 = never seen one): after that, an unsigned message from them is suspicious.
 */
export function sigState(m: SignedMessage, fp: string, signerSince: number): SigState {
  if (m.webhook || m.origin || m.id < 0) return 'none'
  if (m.sig) {
    const ok = checkSig(m.author, m.sig, { edit: m.edited_at > 0, fp, channel: m.channel_id, thread: m.thread_id ?? 0, replyTo: m.reply_to ?? 0, hashes: m.attachments.map((a) => a.hash), body: m.body })
    return ok ? 'ok' : 'bad'
  }
  return signerSince > 0 && Math.max(m.created_at, m.edited_at) > signerSince ? 'unsigned' : 'none'
}
