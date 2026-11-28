// Unsaved-changes tracking for settings forms: which top-level sections differ from the saved copy.

/** Stable JSON (sorted keys) so key order never counts as a change. */
export function stable(v: unknown): string {
  if (Array.isArray(v)) return '[' + v.map(stable).join(',') + ']'
  if (v && typeof v === 'object') {
    return '{' + Object.keys(v as object).sort().map((k) => JSON.stringify(k) + ':' + stable((v as any)[k])).join(',') + '}'
  }
  return JSON.stringify(v ?? null)
}

/** Sections (top-level keys) of `cur` whose content differs from `saved`. */
export function dirtySections(cur: Record<string, unknown> | null, saved: Record<string, unknown> | null): string[] {
  if (!cur || !saved) return []
  return Object.keys(cur).filter((k) => stable(cur[k]) !== stable(saved[k]))
}

export const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v))
