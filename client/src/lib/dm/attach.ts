// Encrypted DM attachments: AES-256-GCM with a fresh key per file; the key, IV and the plaintext's
// SHA-256 travel inside the (already end-to-end encrypted) DM, the ciphertext sits as an opaque blob
// in one of the recipient's mailboxes.
import { b64d, b64e } from '../net/b64'

export const MAX_FILES = 10

/** What a DM says about one attachment. */
export interface AttachRef {
  name: string
  mime: string
  size: number
  /** SHA-256 of the plaintext (base64url): also the local storage key. */
  sha: string
  blob: { host: string; fp: string; id: string }
  key: string
  iv: string
  /** 'voice' = a voice message recorded in the app (a 16-bit WAV) */
  kind?: 'voice'
}

export async function sha256b64(bytes: Uint8Array) {
  return b64e(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)))
}

export async function sealFile(bytes: Uint8Array) {
  const raw = crypto.getRandomValues(new Uint8Array(32))
  const iv = crypto.getRandomValues(new Uint8Array(12))
  const key = await crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt'])
  const cipher = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, bytes))
  return { cipher, key: b64e(raw), iv: b64e(iv), sha: await sha256b64(bytes) }
}

/** Decrypt and check the hash; throws when the blob was changed or the key is wrong. */
export async function openFile(cipher: Uint8Array, ref: Pick<AttachRef, 'key' | 'iv' | 'sha'>) {
  const key = await crypto.subtle.importKey('raw', b64d(ref.key), 'AES-GCM', false, ['decrypt'])
  const plain = new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: b64d(ref.iv) }, key, cipher))
  if ((await sha256b64(plain)) !== ref.sha) throw new Error('attachment hash mismatch')
  return plain
}

/** A DM's attachment list from the other side: keep only well-formed entries. */
export function cleanRefs(v: unknown): AttachRef[] {
  if (!Array.isArray(v)) return []
  const s = (x: unknown, max: number) => typeof x === 'string' && x.length > 0 && x.length <= max
  return v.slice(0, MAX_FILES).filter((a: any) => a && s(a.name, 255) && s(a.mime, 128) && Number.isFinite(a.size) && a.size >= 0 && s(a.sha, 64) &&
    a.blob && s(a.blob.host, 300) && s(a.blob.fp, 64) && s(a.blob.id, 64) && s(a.key, 64) && s(a.iv, 32))
    .map((a: any) => ({ name: a.name.replace(/[\\/]/g, '_'), mime: a.mime, size: a.size, sha: a.sha, blob: { host: a.blob.host, fp: a.blob.fp, id: a.blob.id }, key: a.key, iv: a.iv, ...(a.kind === 'voice' && /^audio\/(wav|wave)$/.test(a.mime) ? { kind: 'voice' as const } : {}) }))
}

/** Only these show inline; everything else is a download. */
export const inlineImage = (mime: string) => /^image\/(png|jpeg|gif|webp|avif)$/.test(mime)
