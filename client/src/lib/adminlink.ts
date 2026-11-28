// "Admin panel" in the server menu: a one-time sign-in link for the server's browser admin panel
// (server/internal/admin). Signed with my key for this server; works once, for 90 seconds, and only
// on the server with this fingerprint. Message format = admin.LoginMessage on the server.
import { bytesToHex, utf8ToBytes } from '@noble/hashes/utils.js'
import { sign, type KeyPair } from './crypto/keys'
import { accountToken } from './crypto/ident'

export function loginMessage(fp: string, expires: number, nonce: string) {
  return `decibel-admin-login\n${fp}\n${expires}\n${nonce}`
}

const b64url = (b: Uint8Array) => btoa(String.fromCharCode(...b)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')

/** origin = the server's own https:// (or http:// on loopback) address, as a browser opens it. */
export function adminLink(origin: string, fp: string, keys: KeyPair, now = Date.now()): string {
  const expires = now + 90_000
  const nonce = bytesToHex(crypto.getRandomValues(new Uint8Array(16)))
  const sig = b64url(sign(keys, utf8ToBytes(loginMessage(fp, expires, nonce))))
  return `${origin}/admin/#login=${accountToken(keys.pub)}.${expires}.${nonce}.${sig}`
}
