// Readable names on any theme: people pick name colors (and hosts role colors) on a dark theme; on a
// light one (Dawn) a light blue or yellow name becomes unreadable. readable() keeps the hue and moves
// the color toward black (light background) or white (dark background) until it reaches 4.5:1.

/** The current chat background, kept up to date by applyTheme (lib/theme.ts). */
export const surface = $state({ bg: '#15131c' })

type RGB = [number, number, number]

export function parseColor(c: string): RGB | null {
  const s = c.trim().toLowerCase()
  let m = s.match(/^#([0-9a-f]{3})$/)
  if (m) return [...m[1]].map((x) => parseInt(x + x, 16)) as RGB
  m = s.match(/^#([0-9a-f]{6})(?:[0-9a-f]{2})?$/)
  if (m) return [0, 2, 4].map((i) => parseInt(m![1].slice(i, i + 2), 16)) as RGB
  m = s.match(/^rgba?\(\s*(\d+)[ ,]+(\d+)[ ,]+(\d+)/)
  if (m) return [Number(m[1]), Number(m[2]), Number(m[3])]
  return null
}

function lum([r, g, b]: RGB): number {
  const f = (v: number) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4 }
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)
}

export function contrast(a: RGB, b: RGB): number {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p)
  return (x + 0.05) / (y + 0.05)
}

const hex = (c: RGB) => '#' + c.map((v) => Math.round(Math.max(0, Math.min(255, v))).toString(16).padStart(2, '0')).join('')

/** color, moved toward black or white just enough to read on bg (min contrast); unknown formats pass through. */
export function readable(color: string, bg: string = surface.bg, min = 4.5): string {
  const c = parseColor(color), b = parseColor(bg)
  if (!c || !b || contrast(c, b) >= min) return color
  const to: RGB = lum(b) > 0.4 ? [0, 0, 0] : [255, 255, 255]
  for (let t = 0.1; t <= 1.0001; t += 0.1) {
    const m: RGB = [0, 1, 2].map((i) => c[i] + (to[i] - c[i]) * t) as RGB
    if (contrast(m, b) >= min) return hex(m)
  }
  return hex(to)
}
