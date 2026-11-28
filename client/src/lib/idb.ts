// Minimal key-value store on IndexedDB (one object store per database).
export interface KV {
  get<T = unknown>(k: string): Promise<T | undefined>
  set(k: string, v: unknown): Promise<void>
  del(k: string): Promise<void>
}

export function idbKV(dbName: string, store = 'kv'): KV {
  let dbp: Promise<IDBDatabase> | null = null
  const db = () => (dbp ??= new Promise((res, rej) => {
    const r = indexedDB.open(dbName, 1)
    r.onupgradeneeded = () => r.result.createObjectStore(store)
    r.onsuccess = () => res(r.result)
    r.onerror = () => rej(r.error)
  }))
  const run = <T>(mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest): Promise<T> =>
    db().then((d) => new Promise<T>((res, rej) => {
      const req = f(d.transaction(store, mode).objectStore(store))
      req.onsuccess = () => res(req.result as T)
      req.onerror = () => rej(req.error)
    }))
  return {
    get: (k) => run('readonly', (s) => s.get(k)),
    set: (k, v) => run('readwrite', (s) => s.put(v, k)),
    del: (k) => run('readwrite', (s) => s.delete(k)),
  }
}

export function memoryKV(): KV {
  const m = new Map<string, unknown>()
  return {
    get: async (k) => m.get(k) as any,
    set: async (k, v) => { m.set(k, v) },
    del: async (k) => { m.delete(k) },
  }
}
