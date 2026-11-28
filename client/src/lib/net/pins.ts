import type { KV } from '../idb'
export { memoryKV } from '../idb'

/** Pinned server fingerprints, keyed by host:port (trust on first use, verified every connect). */
export class Pins {
  constructor(private kv: KV) {}
  get(hostPort: string) { return this.kv.get<string>('pin:' + hostPort) }
  set(hostPort: string, fp: string) { return this.kv.set('pin:' + hostPort, fp) }
  remove(hostPort: string) { return this.kv.del('pin:' + hostPort) }
}
