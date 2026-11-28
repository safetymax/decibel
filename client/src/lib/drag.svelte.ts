// Dragging channels and categories (sidebar and server settings). Pointer events, so it works in
// every webview (HTML5 drag & drop doesn't on Windows). While dragging, a copy of the row floats
// under the pointer and the drop place is marked; Esc cancels. With a threshold the drag only
// starts after the pointer moved a few pixels, so a plain click still opens the channel.
import { dropItems, type DropTarget } from './channels'
import type { Channel, ServerState } from './state/server.svelte'

export class ChannelDrag {
  dragging = $state<number | null>(null)
  hint = $state<DropTarget | null>(null)
  constructor(private server: () => ServerState) {}

  start(e: PointerEvent, c: Channel, row: HTMLElement, threshold = 0) {
    if (e.button !== 0 || this.dragging != null) return
    if (threshold === 0) e.preventDefault()
    const x0 = e.clientX, y0 = e.clientY
    const box = row.getBoundingClientRect()
    const dx = x0 - box.left, dy = y0 - box.top
    let ghost: HTMLElement | null = null
    const begin = () => {
      this.dragging = c.id
      this.hint = null
      ghost = row.cloneNode(true) as HTMLElement
      ghost.classList.add('drag-ghost')
      ghost.classList.remove('lifted', 'dropbefore', 'dropafter', 'dropin')
      ghost.removeAttribute('data-drop')
      ghost.setAttribute('aria-hidden', 'true')
      ghost.style.width = box.width + 'px'
      document.body.appendChild(ghost)
      document.documentElement.classList.add('dragging-channel')
    }
    const place = (ev: PointerEvent) => { if (ghost) ghost.style.transform = `translate(${ev.clientX - dx}px, ${ev.clientY - dy}px)` }
    const move = (ev: PointerEvent) => {
      if (this.dragging == null) {
        if (Math.hypot(ev.clientX - x0, ev.clientY - y0) < threshold) return
        begin()
      }
      place(ev)
      const el = (document.elementFromPoint(ev.clientX, ev.clientY) as HTMLElement | null)?.closest('[data-drop]') as HTMLElement | null
      if (!el) { this.hint = null; return }
      const [kind, id] = el.dataset.drop!.split(':')
      const r = el.getBoundingClientRect()
      const t: DropTarget = { kind: kind as 'chan' | 'cat', id: Number(id), after: ev.clientY > r.top + r.height / 2 }
      this.hint = dropItems(this.server().channels, c.id, t) ? t : null
    }
    const end = async (ev: PointerEvent | KeyboardEvent) => {
      removeEventListener('pointermove', move); removeEventListener('pointerup', end); removeEventListener('keydown', esc)
      const started = this.dragging != null
      const t = this.hint
      this.dragging = null; this.hint = null
      ghost?.remove(); ghost = null
      document.documentElement.classList.remove('dragging-channel')
      if (!started) return
      // The click that ends a drag must not also open the channel or fold the category.
      const swallow = (x: Event) => { x.stopPropagation(); x.preventDefault() }
      addEventListener('click', swallow, { capture: true, once: true })
      setTimeout(() => removeEventListener('click', swallow, { capture: true }), 0)
      if (ev instanceof KeyboardEvent || !t) return
      const server = this.server()
      const items = dropItems(server.channels, c.id, t)
      if (items) try { await server.conn.request('channel.reorder', { items }) } catch (x: any) { alert(x?.msg ?? 'Could not move the channel.') }
    }
    const esc = (ev: KeyboardEvent) => { if (ev.key === 'Escape') end(ev) }
    addEventListener('pointermove', move); addEventListener('pointerup', end); addEventListener('keydown', esc)
  }

  /** CSS class for the row under the pointer: drop before / after / into a category. */
  hintClass(kind: 'chan' | 'cat', id: number) {
    const h = this.hint
    if (!h || h.kind !== kind || h.id !== id) return ''
    const dragged = this.server().channels.find((x) => x.id === this.dragging)
    return kind === 'cat' && dragged?.kind !== 'category' ? 'dropin' : h.after ? 'dropafter' : 'dropbefore'
  }
}
