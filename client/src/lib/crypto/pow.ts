import { sha256 } from '@noble/hashes/sha2.js'

function leadingZeroBits(h: Uint8Array): number {
  let n = 0
  for (const b of h) {
    if (b === 0) { n += 8; continue }
    return n + Math.clz32(b) - 24
  }
  return n
}

/** SHA-256(challenge || pub || nonce) has at least `bits` leading zero bits. */
export function powValid(challenge: Uint8Array, pub: Uint8Array, nonce: Uint8Array, bits: number): boolean {
  if (nonce.length !== 16) return false
  const buf = new Uint8Array(challenge.length + pub.length + 16)
  buf.set(challenge); buf.set(pub, challenge.length); buf.set(nonce, challenge.length + pub.length)
  return leadingZeroBits(sha256(buf)) >= bits
}

/** Brute-force a 16-byte nonce (counter in the last 6 bytes). onProgress gets attempts so far. */
export function solvePow(challenge: Uint8Array, pub: Uint8Array, bits: number, onProgress?: (n: number) => void): Uint8Array {
  const buf = new Uint8Array(challenge.length + pub.length + 16)
  buf.set(challenge); buf.set(pub, challenge.length)
  const off = challenge.length + pub.length
  crypto.getRandomValues(buf.subarray(off, off + 8))
  for (let i = 0; ; i++) {
    let x = i
    for (let j = 15; j >= 10; j--) { buf[off + j] = x & 0xff; x = Math.floor(x / 256) }
    if (leadingZeroBits(sha256(buf)) >= bits) return buf.slice(off)
    if (onProgress && (i & 0x3fff) === 0) onProgress(i)
  }
}
