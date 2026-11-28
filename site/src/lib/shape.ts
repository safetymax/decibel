/** Path for a speech-tail box: three soft corners (r) and a tight bottom-left corner (rb). */
export function tailPath(x: number, y: number, w: number, h: number, r = 14, rb = 4): string {
  return [
    `M${x + r} ${y}`, `H${x + w - r}`, `A${r} ${r} 0 0 1 ${x + w} ${y + r}`,
    `V${y + h - r}`, `A${r} ${r} 0 0 1 ${x + w - r} ${y + h}`,
    `H${x + rb}`, `A${rb} ${rb} 0 0 1 ${x} ${y + h - rb}`,
    `V${y + r}`, `A${r} ${r} 0 0 1 ${x + r} ${y}`, 'Z',
  ].join(' ');
}
