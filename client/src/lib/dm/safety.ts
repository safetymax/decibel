// Safety number: both friends compute the same 30 digits from both account keys. Every device list
// is signed by the account key, so matching numbers prove nobody sits in the middle, and adding a
// device doesn't change the number (multi-device, 2026-11-25; v1 also mixed in one device key).
import { sha256 } from '@noble/hashes/sha2.js'
import { utf8ToBytes } from '@noble/hashes/utils.js'

export function safetyNumber(a: string, b: string): string {
  const [x, y] = [a, b].sort()
  const h = sha256(utf8ToBytes(`decibel-safety-v2|${x}|${y}`))
  const groups: string[] = []
  for (let i = 0; i < 6; i++) {
    let n = 0
    for (let j = 0; j < 5; j++) n = (n * 256 + h[i * 5 + j]) % 100000
    groups.push(String(n).padStart(5, '0'))
  }
  return groups.join(' ')
}
