/** Keeps a chat scroller at the newest message while the reader is at the bottom.
 *  - Only a real move UP (scrollTop decreasing) unsticks. Content growing above (pictures, previews,
 *    the browser's scroll anchoring) can fire scroll events far from the bottom; those must not unstick.
 *  - Watches both the content and the scroller itself: the visible area shrinks when the reply bar,
 *    the typing line or a taller composer appears, which doesn't change the content size. */
export type ScrollBox = { scrollTop: number; scrollHeight: number; clientHeight: number }

export class Stick {
  stick = true
  private lastTop = 0
  constructor(private el: () => ScrollBox | undefined, private near = 80) {}

  /** Scroll to the bottom if we stick. */
  pin = () => {
    const s = this.el()
    if (!this.stick || !s) return
    s.scrollTop = s.scrollHeight
    this.lastTop = s.scrollTop
  }

  /** Call from the scroll handler. Returns whether the view is at the bottom now. */
  update(): boolean {
    const s = this.el()
    if (!s) return this.stick
    const top = s.scrollTop
    const atBottom = s.scrollHeight - top - s.clientHeight < this.near
    if (atBottom) this.stick = true
    else if (top < this.lastTop - 1) this.stick = false
    this.lastTop = top
    return atBottom
  }

  /** Re-pin whenever the content or the scroller changes size. Returns the cleanup. */
  observe(content: Element, scroller: Element): () => void {
    const ro = new ResizeObserver(() => this.pin())
    ro.observe(content)
    ro.observe(scroller)
    return () => ro.disconnect()
  }

  /** Start fresh (new channel): stick to the bottom again. */
  reset() {
    this.stick = true
    this.lastTop = 0
  }
}
