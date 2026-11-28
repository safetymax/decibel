/** Voice activity gate: opens when the mic level passes the threshold, stays open for a short hold
 *  so words don't get clipped, and never flickers faster than the hold. */
export class VoiceGate {
  private openUntil = 0
  constructor(public thresholdDb = -50, public holdMs = 300) {}
  update(levelDb: number, now: number): boolean {
    if (levelDb >= this.thresholdDb) this.openUntil = now + this.holdMs
    return now < this.openUntil
  }
}

/** A key binding like "Alt+KeyV" or "Backquote" (KeyboardEvent.code plus modifiers). */
export interface Binding { code: string; ctrl: boolean; alt: boolean; shift: boolean; meta: boolean }

export function parseBinding(s: string): Binding | null {
  if (!s) return null
  const parts = s.split('+')
  const code = parts.pop() ?? ''
  if (!code) return null
  const has = (m: string) => parts.some((p) => p.toLowerCase() === m)
  return { code, ctrl: has('ctrl'), alt: has('alt'), shift: has('shift'), meta: has('meta') || has('super') }
}

export function formatBinding(e: { code: string; ctrlKey: boolean; altKey: boolean; shiftKey: boolean; metaKey: boolean }): string {
  const mods = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Super'].filter(Boolean)
  return [...mods, e.code].join('+')
}

const MOD_CODES = /^(Control|Alt|Shift|Meta|OS)(Left|Right)?$/

/** Does a key event press the binding? Modifier keys alone never count. */
export function matches(b: Binding | null, e: { code: string; ctrlKey: boolean; altKey: boolean; shiftKey: boolean; metaKey: boolean }) {
  if (!b || MOD_CODES.test(e.code)) return false
  return e.code === b.code && e.ctrlKey === b.ctrl && e.altKey === b.alt && e.shiftKey === b.shift && e.metaKey === b.meta
}

/** Human label: "Alt+KeyV" -> "Alt + V". */
export function bindingLabel(s: string) {
  if (!s) return 'Not set'
  return s.split('+').map((p) => p.replace(/^Key/, '').replace(/^Digit/, '').replace('Backquote', '`')).join(' + ')
}
