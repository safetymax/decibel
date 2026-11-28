import { sha256 } from '@noble/hashes/sha2.js'
import { hkdf } from '@noble/hashes/hkdf.js'
import { bytesToHex, utf8ToBytes } from '@noble/hashes/utils.js'

const B32 = 'abcdefghijklmnopqrstuvwxyz234567'

export function b32encode(b: Uint8Array): string {
  let bits = 0, val = 0, out = ''
  for (const byte of b) {
    val = (val << 8) | byte; bits += 8
    while (bits >= 5) { out += B32[(val >>> (bits - 5)) & 31]; bits -= 5 }
  }
  if (bits > 0) out += B32[(val << (5 - bits)) & 31]
  return out
}

export function b32decode(s: string): Uint8Array {
  let bits = 0, val = 0
  const out: number[] = []
  for (const ch of s) {
    const i = B32.indexOf(ch)
    if (i < 0) throw new Error('base32: bad character')
    val = (val << 5) | i; bits += 5
    if (bits >= 8) { out.push((val >>> (bits - 8)) & 0xff); bits -= 8 }
  }
  if (bits >= 5 || (val & ((1 << bits) - 1)) !== 0) throw new Error('base32: bad padding')
  return new Uint8Array(out)
}

/** Uppercase hex of the first 16 bytes of SHA-256(pub). */
export function fingerprint(pub: Uint8Array): string {
  return bytesToHex(sha256(pub).slice(0, 16)).toUpperCase()
}

export function formatFingerprint(fp: string): string {
  return (fp.match(/.{4}/g) ?? []).join('-')
}

export function accountToken(pub: Uint8Array): string {
  return 'db1-' + b32encode(pub)
}

export function parseAccountToken(s: string): Uint8Array {
  if (!s.startsWith('db1-')) throw new Error('token: bad prefix')
  const b = b32decode(s.slice(4))
  if (b.length !== 32) throw new Error('token: bad length')
  return b
}

/** Per-server persona seed: HKDF-SHA256(master, salt=serverFp, info="decibel-persona-v1"). */
export function derivePersonaSeed(masterSeed: Uint8Array, serverFp: string): Uint8Array {
  return hkdf(sha256, masterSeed, utf8ToBytes(serverFp), utf8ToBytes('decibel-persona-v1'), 32)
}
