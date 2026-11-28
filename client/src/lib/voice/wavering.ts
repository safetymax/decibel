// The speaking indicator Max picked (2026-11-26): short bars all around the profile picture that
// grow outward with the voice. Pure math here (tested); ui/SpeakingRing.svelte draws it.

/** Bars as [x1, y1, x2, y2] around (0,0): n bars starting at radius r0, up to maxLen long. */
export function ringBars(amp: number, t: number, n: number, r0: number, maxLen: number): [number, number, number, number][] {
  const out: [number, number, number, number][] = []
  if (amp <= 0.01) return out
  for (let i = 0; i < n; i++) {
    const a = (i / n) * Math.PI * 2 - Math.PI / 2
    // Slow, smooth variation per bar (no random jumps): two slow waves + a faster small one.
    const wob = 0.15 + (0.85 * Math.abs(Math.sin(t * 2.2 + i * 0.9) * Math.sin(t * 1.3 + i * 0.37) + 0.35 * Math.sin(t * 3.7 + i * 2.1))) / 1.35
    const len = Math.min(maxLen, amp * maxLen * wob)
    if (len < 0.5) continue
    const c = Math.cos(a), s = Math.sin(a)
    out.push([c * r0, s * r0, c * (r0 + len), s * (r0 + len)])
  }
  return out
}

/** Eases the drawn loudness toward the target (fast in, slower out), so it never jumps or blinks. */
export function easeAmp(amp: number, target: number, dtMs: number): number {
  const k = target > amp ? 0.012 : 0.006 // per ms
  return amp + (target - amp) * Math.min(1, k * dtMs)
}

/** A level in dB (-100..0) as 0..1 for the ring (speech is roughly -50..-10 dB). */
export const dbToAmp = (db: number) => Math.max(0, Math.min(1, (db + 55) / 45))

/** Bar count and sizes for an avatar size in px. */
export function ringGeometry(size: number) {
  return { n: size >= 56 ? 36 : size >= 32 ? 28 : 20, r0: size * 0.6, maxLen: Math.max(4, size * 0.24), stroke: Math.max(1.4, size * 0.045) }
}
