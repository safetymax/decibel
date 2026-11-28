/** Soft, short cues (no alarms, no sharp attacks). A *sound set* changes only the timbre and pitch;
 *  every cue keeps its shape in every set (rising = someone joins, falling = someone leaves), so a
 *  cue means the same thing whatever set you pick. All synthesized: no sound files. */
const NOTES: Record<string, [number, number]> = {
  join: [523.25, 659.25], // C5 -> E5, rising
  leave: [659.25, 523.25], // falling
  on: [587.33, 587.33],
  off: [440, 440],
  other_join: [392, 493.88],
  other_leave: [493.88, 392],
  notify: [659.25, 783.99], // E5 -> G5, a soft 'something for you'
}
export const CUES = Object.keys(NOTES)

export interface SoundSet {
  label: string
  desc: string
  wave: OscillatorType
  /** Semitones up/down from the base notes. */
  shift: number
  /** Seconds: fade in (never sharp), fade out, gap between the two notes. */
  attack: number
  decay: number
  gap: number
  /** Overtones as [frequency ratio, gain] (1 = the note itself). */
  partials: [number, number][]
  /** Low-pass cutoff in Hz (0 = none). */
  lowpass: number
}

export const SOUND_SETS = {
  soft: { label: 'Soft', desc: 'Two quiet round notes (the original).', wave: 'sine', shift: 0, attack: 0.03, decay: 0.22, gap: 0.09, partials: [[1, 1]], lowpass: 0 },
  wood: { label: 'Wood', desc: 'Short and dry, like a small wooden xylophone.', wave: 'sine', shift: -5, attack: 0.012, decay: 0.16, gap: 0.08, partials: [[1, 1], [4, 0.16]], lowpass: 2400 },
  glass: { label: 'Glass', desc: 'A light bell that fades out slowly.', wave: 'sine', shift: 0, attack: 0.02, decay: 0.55, gap: 0.12, partials: [[1, 1], [2.76, 0.1]], lowpass: 3000 },
  warm: { label: 'Warm', desc: 'Low and mellow, for people who find high tones piercing.', wave: 'triangle', shift: -12, attack: 0.04, decay: 0.3, gap: 0.1, partials: [[1, 1], [2, 0.25]], lowpass: 900 },
} satisfies Record<string, SoundSet>
export type SoundSetId = keyof typeof SOUND_SETS

let pick: () => string = () => 'soft'
/** The app tells us where to read the chosen set (Settings > Notifications > Sound style). */
export function setSoundSet(get: () => string) { pick = get }

/** What a cue plays in a set: each note's frequency, start offset and the envelope (tested). */
export function plan(kind: string, setId: string, volume: number) {
  const n = NOTES[kind]
  if (!n) return null
  const set: SoundSet = (SOUND_SETS as Record<string, SoundSet>)[setId] ?? SOUND_SETS.soft
  const k = Math.pow(2, set.shift / 12)
  // Overtones add energy: share the volume so a set is never louder than 'soft'.
  const total = set.partials.reduce((a, [, g]) => a + g, 0)
  return {
    set,
    notes: n.map((f, i) => ({
      start: i * set.gap,
      voices: set.partials.map(([r, g]) => ({ freq: f * k * r, gain: (volume * g) / total })),
    })),
    length: (n.length - 1) * set.gap + set.attack + set.decay,
  }
}

let ctx: AudioContext | null = null

export function softCue(kind: keyof typeof NOTES | string, volume = 0.06, setId = pick()) {
  const p = plan(kind, setId, volume)
  if (!p || typeof AudioContext === 'undefined') return
  try {
    ctx ??= new AudioContext()
    const c = ctx
    const t0 = c.currentTime + 0.01
    let out: AudioNode = c.destination
    if (p.set.lowpass) {
      const lp = c.createBiquadFilter()
      lp.type = 'lowpass'
      lp.frequency.value = p.set.lowpass
      lp.connect(c.destination)
      out = lp
    }
    for (const note of p.notes) {
      const s = t0 + note.start
      for (const v of note.voices) {
        const o = c.createOscillator()
        const g = c.createGain()
        o.type = p.set.wave
        o.frequency.value = v.freq
        g.gain.setValueAtTime(0, s)
        g.gain.linearRampToValueAtTime(v.gain, s + p.set.attack)
        g.gain.exponentialRampToValueAtTime(0.0001, s + p.set.attack + p.set.decay)
        o.connect(g).connect(out)
        o.start(s)
        o.stop(s + p.set.attack + p.set.decay + 0.03)
      }
    }
  } catch { /* audio not available */ }
}
