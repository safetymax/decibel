// A person's color for voice room tiles (Max 2026-11-27): the average color along the edge of their
// profile picture (what surrounds the face), else their accent color. Computed once per picture.
import type { ServerState } from './state/server.svelte'

const cache = $state<Record<string, string>>({})
const pending = new Set<string>()

/** Average of the opaque pixels on the outer ring of an RGBA image (w×h), as #rrggbb; null if none. */
export function edgeColor(px: Uint8ClampedArray, w: number, h: number, ring = 3): string | null {
  let r = 0, g = 0, b = 0, n = 0
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      if (x >= ring && x < w - ring && y >= ring && y < h - ring) continue
      const i = (y * w + x) * 4
      if (px[i + 3] < 128) continue // transparent edges don't count
      r += px[i]; g += px[i + 1]; b += px[i + 2]; n++
    }
  }
  if (!n) return null
  const hex = (v: number) => Math.round(v / n).toString(16).padStart(2, '0')
  return '#' + hex(r) + hex(g) + hex(b)
}

async function compute(url: string): Promise<string | null> {
  const res = await fetch(url)
  if (!res.ok) return null
  const bmp = await createImageBitmap(await res.blob())
  const s = 32
  const c = new OffscreenCanvas(s, s)
  const ctx = c.getContext('2d', { willReadFrequently: true })
  if (!ctx) return null
  ctx.drawImage(bmp, 0, 0, s, s)
  bmp.close()
  return edgeColor(ctx.getImageData(0, 0, s, s).data, s, s)
}

/** The tile color for this member (reactive: the picture's color appears once it's computed). */
export function tileColor(server: ServerState, token: string): string {
  const p = server.profiles[token]
  const fallback = p?.accent ?? '#3a3d4a'
  const hash = p?.avatar
  if (!hash) return fallback
  if (hash in cache) return cache[hash] || fallback
  if (!pending.has(hash) && typeof OffscreenCanvas !== 'undefined') {
    pending.add(hash)
    compute(server.fileUrl(hash, true)).then((c) => { cache[hash] = c ?? '' }, () => { cache[hash] = '' })
  }
  return fallback
}
