<script lang="ts">
  // Fit a picture into the avatar or banner frame: drag to move, wheel or slider to zoom.
  // The result is a new picture exactly the frame's shape (so it looks right everywhere).
  // Animated GIFs: use them as they are, or crop into a still picture.
  import { onMount } from 'svelte'
  import Icon from '../lib/icons/Icon.svelte'

  let { file, kind, ondone, oncancel }: { file: File; kind: 'avatar' | 'icon' | 'banner' | 'nameplate'; ondone: (b: Blob) => void; oncancel: () => void } = $props()
  // Nameplates sit behind a name in the member list (a wide strip, about 5.3 : 1).
  const square = kind === 'avatar' || kind === 'icon'
  const OUT = square ? { w: 512, h: 512 } : kind === 'nameplate' ? { w: 1060, h: 200 } : { w: 1500, h: 450 }
  const VIEW = square ? { w: 320, h: 320 } : kind === 'nameplate' ? { w: 480, h: 90 } : { w: 500, h: 150 }
  const TITLE = kind === 'avatar' ? 'Fit your avatar' : kind === 'icon' ? 'Fit the server icon' : kind === 'nameplate' ? 'Fit your nameplate' : 'Fit your banner'
  const animated = file.type === 'image/gif'

  let img = $state<HTMLImageElement | null>(null)
  let url = $state('')
  let zoom = $state(1) // 1 = the picture just covers the frame
  let x = $state(0), y = $state(0) // offset of the picture's center from the frame's center, in view px
  let err = $state('')
  let base = $derived(img ? Math.max(VIEW.w / img.naturalWidth, VIEW.h / img.naturalHeight) : 1)
  let dw = $derived(img ? img.naturalWidth * base * zoom : 0)
  let dh = $derived(img ? img.naturalHeight * base * zoom : 0)

  onMount(() => {
    url = URL.createObjectURL(file)
    const i = new Image()
    i.onload = () => (img = i)
    i.onerror = () => (err = "This picture can't be opened.")
    i.src = url
    return () => URL.revokeObjectURL(url)
  })
  /** Keep the frame covered: the picture can't be moved past its edges. */
  function clamp() {
    const mx = Math.max(0, (dw - VIEW.w) / 2), my = Math.max(0, (dh - VIEW.h) / 2)
    x = Math.max(-mx, Math.min(mx, x)); y = Math.max(-my, Math.min(my, y))
  }
  function setZoom(z: number) { zoom = Math.max(1, Math.min(5, z)); clamp() }

  let drag: { px: number; py: number; x: number; y: number } | null = null
  function down(e: PointerEvent) { (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId); drag = { px: e.clientX, py: e.clientY, x, y } }
  function move(e: PointerEvent) { if (!drag) return; x = drag.x + e.clientX - drag.px; y = drag.y + e.clientY - drag.py; clamp() }
  function up() { drag = null }
  function wheel(e: WheelEvent) { e.preventDefault(); setZoom(zoom * (e.deltaY < 0 ? 1.08 : 1 / 1.08)) }
  function key(e: KeyboardEvent) {
    const step = e.shiftKey ? 20 : 5
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); oncancel() }
    else if (e.key === 'Enter') { e.preventDefault(); apply() }
    else if (e.key === 'ArrowLeft') { x += step; clamp() } else if (e.key === 'ArrowRight') { x -= step; clamp() }
    else if (e.key === 'ArrowUp') { y += step; clamp() } else if (e.key === 'ArrowDown') { y -= step; clamp() }
    else if (e.key === '+' || e.key === '=') setZoom(zoom * 1.1)
    else if (e.key === '-') setZoom(zoom / 1.1)
  }

  /** Draw the framed part at the output size. */
  async function apply() {
    if (!img) return
    const c = document.createElement('canvas')
    c.width = OUT.w; c.height = OUT.h
    const k = OUT.w / VIEW.w
    const ctx = c.getContext('2d')!
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(img, (VIEW.w / 2 + x - dw / 2) * k, (VIEW.h / 2 + y - dh / 2) * k, dw * k, dh * k)
    const blob = await new Promise<Blob | null>((r) => c.toBlob(r, 'image/webp', 0.9))
    // Not every webview encodes WebP: fall back to PNG (avatars keep transparency) or JPEG (banners).
    const out = blob && blob.type === 'image/webp' ? blob : await new Promise<Blob | null>((r) => c.toBlob(r, square ? 'image/png' : 'image/jpeg', 0.9))
    if (out) ondone(out)
    else err = 'Could not create the picture.'
  }
</script>

<svelte:window onkeydown={key} />
<div class="scrim" role="presentation" onclick={oncancel}></div>
<div class="crop" role="dialog" aria-modal="true" aria-label={TITLE}>
  <h2>{TITLE}</h2>
  <p class="muted small">Drag to move the picture, scroll or use the slider to zoom. Arrow keys work too.</p>
  {#if err}<p class="error-text">{err}</p>{/if}
  <div class="stage" style:width="{VIEW.w}px" style:height="{VIEW.h}px" role="application" aria-label="Picture position"
    onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up} onwheel={wheel}>
    {#if img}<img src={url} alt="" draggable="false" style:width="{dw}px" style:height="{dh}px" style:left="{VIEW.w / 2 + x - dw / 2}px" style:top="{VIEW.h / 2 + y - dh / 2}px" />{/if}
    <div class="frame" class:av={square}></div>
  </div>
  <label class="zoom"><Icon name="image" size={14} /><input type="range" min="1" max="5" step="0.01" value={zoom} oninput={(e) => setZoom(Number((e.target as HTMLInputElement).value))} aria-label="Zoom" /><Icon name="image" size={20} /></label>
  {#if animated}<p class="faint small">This is an animated picture. Fitting it makes a still picture; "Use as it is" keeps the animation.</p>{/if}
  <div class="row">
    <button class="btn ghost" onclick={oncancel}>Cancel</button>
    {#if animated}<button class="btn" onclick={() => ondone(file)}>Use as it is</button>{/if}
    <button class="btn primary" disabled={!img} onclick={apply}><Icon name="check" size={16} /> Apply</button>
  </div>
</div>

<style>
  .scrim { position: fixed; inset: 0; background: rgba(5, 3, 10, 0.6); z-index: 90; }
  .crop { animation: none; position: fixed; z-index: 91; left: 50%; top: 50%; transform: translate(-50%, -50%); background: var(--db-surface); border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 18px; box-shadow: var(--db-shadow); display: flex; flex-direction: column; align-items: center; gap: 12px; max-width: calc(100vw - 32px); }
  h2 { margin: 0; align-self: flex-start; }
  .small { font-size: 0.8125rem; margin: 0; align-self: flex-start; }
  .stage { position: relative; overflow: hidden; background: #000; cursor: grab; touch-action: none; user-select: none; border-radius: var(--db-radius-sm); }
  .stage:active { cursor: grabbing; }
  .stage img { position: absolute; max-width: none; pointer-events: none; }
  /* Darken outside the avatar shape so the result is easy to judge. */
  .frame { position: absolute; inset: 0; pointer-events: none; box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.7); }
  .frame.av { inset: 0; border-radius: var(--db-shape-avatar); box-shadow: 0 0 0 400px rgba(0, 0, 0, 0.45), inset 0 0 0 2px rgba(255, 255, 255, 0.8); }
  .zoom { display: flex; align-items: center; gap: 8px; color: var(--db-text-3); width: 100%; max-width: 320px; }
  .zoom input { flex: 1; accent-color: var(--db-accent); }
  .row { display: flex; gap: 8px; align-self: flex-end; }
</style>
