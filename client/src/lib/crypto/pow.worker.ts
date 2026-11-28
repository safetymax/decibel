import { solvePow } from './pow'

self.onmessage = (e: MessageEvent<{ challenge: Uint8Array; pub: Uint8Array; bits: number }>) => {
  const { challenge, pub, bits } = e.data
  const nonce = solvePow(challenge, pub, bits, (n) => self.postMessage({ progress: n }))
  self.postMessage({ nonce })
}
