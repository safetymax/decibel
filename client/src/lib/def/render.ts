// Renders a validated DEF effect into a profile card. Everything is built from
// validated values (colors are #hex, numbers are bounded integers); no user
// strings reach CSS or HTML.
import { interp, type DEF, type DEFLayer } from './validate'

export interface RenderOpts { reduceMotion: boolean; assets: (hash: string) => string }
export interface Rendered { destroy(): void }

interface Anim { el: HTMLElement; layer: DEFLayer; base: { opacity: number } }

const pct = (n: number) => `${n / 10}%`

export function renderEffect(host: HTMLElement, def: DEF, opts: RenderOpts): Rendered {
  const root = document.createElement('div')
  root.dataset.fxRoot = ''
  Object.assign(root.style, { position: 'absolute', inset: '0', pointerEvents: 'none', overflow: 'hidden', borderRadius: 'inherit', zIndex: '0' })
  host.prepend(root)
  const restores: (() => void)[] = []
  const anims: Anim[] = []
  const particleLayers: { canvas: HTMLCanvasElement; layer: DEFLayer; img?: HTMLImageElement }[] = []
  const slot = (n: string) => host.querySelector<HTMLElement>(`[data-fx=${n}]`)

  const styleEl = (el: HTMLElement, s: Partial<CSSStyleDeclaration>) => {
    const prev: Record<string, string> = {}
    for (const k of Object.keys(s)) prev[k] = (el.style as any)[k]
    Object.assign(el.style, s)
    restores.push(() => Object.assign(el.style, prev))
  }
  const layerDiv = (s: Partial<CSSStyleDeclaration>) => {
    const d = document.createElement('div')
    d.dataset.fxLayer = ''
    Object.assign(d.style, { position: 'absolute', inset: '0' }, s)
    root.appendChild(d)
    return d
  }

  for (const l of def.layers) {
    let target: HTMLElement | null = null
    switch (l.kind) {
      case 'gradient':
        target = layerDiv({ backgroundImage: `linear-gradient(${l.angle}deg, ${l.stops.map((s: any) => `${s.color} ${s.at / 10}%`).join(', ')})` })
        break
      case 'image': {
        const img = document.createElement('img')
        img.dataset.fxLayer = ''
        img.src = opts.assets(l.asset)
        img.alt = ''
        Object.assign(img.style, { position: 'absolute', left: pct(l.x), top: pct(l.y), width: pct(l.w), height: pct(l.h), opacity: String(l.opacity / 1000), objectFit: 'cover' })
        root.appendChild(img)
        target = img
        break
      }
      case 'frame': {
        const glow = l.style === 'glow' ? `0 0 ${l.width * 4}px ${l.color}` : 'none'
        const border = `${l.width}px ${l.style === 'double' ? 'double' : 'solid'} ${l.color}`
        const av = slot('avatar')
        if (l.target === 'avatar' && av) {
          styleEl(av, { outline: border, outlineOffset: '2px', boxShadow: glow, borderRadius: 'var(--db-shape-avatar)' })
          target = av
        } else {
          target = layerDiv({ border, boxShadow: l.style === 'glow' ? `inset ${glow}` : 'none', borderRadius: 'inherit' })
        }
        break
      }
      case 'name': {
        const n = slot('name')
        if (n) {
          const grad = l.colors.length > 1 ? `linear-gradient(90deg, ${l.colors.join(', ')})` : `linear-gradient(${l.colors[0]}, ${l.colors[0]})`
          styleEl(n, { backgroundImage: grad, webkitBackgroundClip: 'text', backgroundClip: 'text', color: 'transparent',
            filter: l.glow ? `drop-shadow(0 0 ${Math.round(l.glow / 100)}px ${l.colors[0]})` : '' } as any)
          target = n
        }
        break
      }
      case 'particles': {
        if (opts.reduceMotion) break
        const c = document.createElement('canvas')
        c.dataset.fxLayer = ''
        Object.assign(c.style, { position: 'absolute', inset: '0', width: '100%', height: '100%' })
        root.appendChild(c)
        let img: HTMLImageElement | undefined
        if (/^[0-9a-f]{64}$/.test(l.shape)) { img = new Image(); img.src = opts.assets(l.shape) }
        particleLayers.push({ canvas: c, layer: l, img })
        target = c
        break
      }
    }
    if (target && l.keys) anims.push({ el: target, layer: l, base: { opacity: Number(getComputedStyle?.(target)?.opacity ?? 1) || 1 } })
  }

  const applyKeys = (phase: number) => {
    const w = host.clientWidth || 300, h = host.clientHeight || 200
    for (const a of anims) {
      const ease = a.layer.easing === 'ease'
      const k = a.layer.keys as Record<string, number>[]
      const op = interp(k, 'opacity', phase, ease)
      const x = interp(k, 'x', phase, ease) ?? 0, y = interp(k, 'y', phase, ease) ?? 0
      const sc = interp(k, 'scale', phase, ease), rot = interp(k, 'rotate', phase, ease) ?? 0
      const hue = interp(k, 'hue', phase, ease)
      if (op !== undefined) a.el.style.opacity = String(op / 1000)
      a.el.style.transform = `translate(${(x / 1000) * w}px, ${(y / 1000) * h}px) scale(${sc === undefined ? 1 : sc / 1000}) rotate(${rot / 10}deg)`
      if (hue !== undefined && a.layer.kind !== 'name') a.el.style.filter = `hue-rotate(${hue}deg)`
    }
  }
  applyKeys(0)

  // Particle simulation (positions in canvas pixels).
  type Pt = { x: number; y: number; vx: number; vy: number; age: number }
  const sims = particleLayers.map((p) => ({ ...p, pts: [] as Pt[], acc: 0 }))
  const areaRect = (area: string) => {
    const el = area === 'card' ? null : slot(area)
    const hr = host.getBoundingClientRect()
    if (!el) return { x: 0, y: 0, w: hr.width || 300, h: hr.height || 200 }
    const r = el.getBoundingClientRect()
    return { x: r.left - hr.left, y: r.top - hr.top, w: r.width || 40, h: r.height || 40 }
  }
  const step = (dt: number) => {
    for (const s of sims) {
      const ctx = s.canvas.getContext('2d')
      if (!ctx) continue
      const W = (s.canvas.width = host.clientWidth || 300), H = (s.canvas.height = host.clientHeight || 200)
      const l = s.layer
      s.acc += (l.rate * dt) / 1000
      const area = areaRect(l.area)
      while (s.acc >= 1 && s.pts.length < l.max) {
        s.acc--
        const ang = Math.random() * Math.PI * 2, sp = (l.speed / 1000) * 120 * (0.5 + Math.random() * 0.5)
        s.pts.push({ x: area.x + Math.random() * area.w, y: area.y + Math.random() * area.h, vx: Math.cos(ang) * sp, vy: Math.sin(ang) * sp, age: 0 })
      }
      if (s.acc > 1) s.acc = 1
      ctx.clearRect(0, 0, W, H)
      ctx.fillStyle = ctx.strokeStyle = l.color
      s.pts = s.pts.filter((p) => (p.age += dt) < l.life_ms)
      for (const p of s.pts) {
        p.vy += ((l.gravity / 1000) * 200 * dt) / 1000
        p.x += (p.vx * dt) / 1000
        p.y += (p.vy * dt) / 1000
        // Fade in and out slowly (no blinking): alpha follows a smooth hump over the particle's life.
        ctx.globalAlpha = Math.sin(Math.PI * (p.age / l.life_ms)) * 0.9
        if (s.img?.complete) ctx.drawImage(s.img, p.x - 6, p.y - 6, 12, 12)
        else if (l.shape === 'spark') { ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(p.x, p.y); ctx.lineTo(p.x - p.vx * 0.05, p.y - p.vy * 0.05); ctx.stroke() }
        else if (l.shape === 'star') { ctx.beginPath(); for (let i = 0; i < 8; i++) { const r = i % 2 ? 1 : 3, a = (i * Math.PI) / 4; ctx.lineTo(p.x + Math.cos(a) * r, p.y + Math.sin(a) * r) } ctx.fill() }
        else { ctx.beginPath(); ctx.arc(p.x, p.y, 1.6, 0, Math.PI * 2); ctx.fill() }
      }
      ctx.globalAlpha = 1
    }
  }

  let raf = 0, start = 0, last = 0, running = false
  const frame = (t: number) => {
    if (!running) return
    if (!start) start = last = t
    const elapsed = t - start
    let phase = (elapsed % def.duration_ms) / def.duration_ms * 1000
    if (!def.loop && elapsed >= def.duration_ms) phase = 1000
    applyKeys(phase)
    step(Math.min(64, t - last))
    last = t
    if (def.loop || elapsed < def.duration_ms || sims.length) raf = requestAnimationFrame(frame)
  }
  const play = () => { if (running) return; running = true; start = 0; raf = requestAnimationFrame(frame) }
  const stop = () => { running = false; cancelAnimationFrame(raf); applyKeys(0); for (const s of sims) { s.pts = []; s.canvas.getContext('2d')?.clearRect(0, 0, s.canvas.width, s.canvas.height) } }

  const animated = !opts.reduceMotion && (anims.length > 0 || sims.length > 0)
  const enter = () => play(), leave = () => stop()
  if (animated) {
    if (def.trigger === 'hover') { host.addEventListener('mouseenter', enter); host.addEventListener('mouseleave', leave) }
    else play()
  }

  return {
    destroy() {
      running = false
      cancelAnimationFrame(raf)
      host.removeEventListener('mouseenter', enter)
      host.removeEventListener('mouseleave', leave)
      root.remove()
      for (const r of restores.reverse()) r()
    },
  }
}
