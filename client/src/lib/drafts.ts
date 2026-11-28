// Unsent text per channel. In memory, mirrored to localStorage when it is available (survives a
// reload; a per-device convenience, never synced anywhere).
const KEY = 'decibel.drafts'
const mem = new Map<string, string>()
try { for (const [k, v] of Object.entries(JSON.parse(localStorage.getItem(KEY) ?? '{}'))) if (typeof v === 'string') mem.set(k, v) } catch { /* no storage */ }

let timer: ReturnType<typeof setTimeout> | null = null
function persist() {
  if (timer) return
  timer = setTimeout(() => {
    timer = null
    try { localStorage.setItem(KEY, JSON.stringify(Object.fromEntries([...mem].slice(-200)))) } catch { /* no storage */ }
  }, 500)
}

export function getDraft(key: string) { return mem.get(key) ?? '' }
export function setDraft(key: string, text: string) {
  if (text.trim()) mem.set(key, text.slice(0, 8000)); else mem.delete(key)
  persist()
}
export const hasDraft = (key: string) => mem.has(key)
export const draftCount = () => mem.size
/** Settings > Advanced: forget every unsent draft on this device. */
export function clearDrafts() {
  mem.clear()
  try { localStorage.removeItem(KEY) } catch { /* no storage */ }
}
