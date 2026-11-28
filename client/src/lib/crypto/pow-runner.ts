// Runs the proof-of-work in a Web Worker so the UI stays responsive.
export function solvePowInWorker(challenge: Uint8Array, pub: Uint8Array, bits: number, onProgress?: (expectedFraction: number) => void): Promise<Uint8Array> {
  return new Promise((resolve, reject) => {
    const w = new Worker(new URL('./pow.worker.ts', import.meta.url), { type: 'module' })
    const expected = Math.pow(2, bits)
    w.onmessage = (e) => {
      if (e.data.nonce) { w.terminate(); resolve(e.data.nonce) }
      else if (onProgress) onProgress(Math.min(0.99, e.data.progress / expected))
    }
    w.onerror = (e) => { w.terminate(); reject(e) }
    w.postMessage({ challenge, pub, bits })
  })
}
