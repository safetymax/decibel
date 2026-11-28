// Lazy loader for the Olm WebAssembly module (client/olm-wasm, built by tools/build-olm.sh).
import init, * as olm from './olm/decibel_olm.js'

export type Olm = typeof olm
let ready: Promise<Olm> | null = null

/** Load once. Tests pass the wasm bytes (no fetch in Node). */
export function loadOlm(bytes?: BufferSource): Promise<Olm> {
  ready ??= (bytes ? Promise.resolve(olm.initSync({ module: bytes })) : init()).then(() => olm)
  return ready
}
