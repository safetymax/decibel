/** A random id for naming native voice/screen sessions (randomUUID needs a secure context). */
export function rid(): string {
  const b = new Uint8Array(12)
  crypto.getRandomValues(b)
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
}
