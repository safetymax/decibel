import { ed25519 } from '@noble/curves/ed25519.js'

export interface KeyPair { priv: Uint8Array; pub: Uint8Array }

export const keyPairFromSeed = (seed: Uint8Array): KeyPair => ({ priv: seed, pub: ed25519.getPublicKey(seed) })
export const sign = (k: KeyPair, msg: Uint8Array) => ed25519.sign(msg, k.priv)
export const verify = (pub: Uint8Array, msg: Uint8Array, sig: Uint8Array) => {
  try { return ed25519.verify(sig, msg, pub) } catch { return false }
}

export function concat(...parts: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0))
  let o = 0
  for (const p of parts) { out.set(p, o); o += p.length }
  return out
}
