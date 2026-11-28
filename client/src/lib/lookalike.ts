// Pretending to be someone: same name (or one that looks the same) as another member or a friend.
// Used for hints in the member card; never blocks anything by itself.

const SWAP: Record<string, string> = {
  '0': 'o', '1': 'l', '3': 'e', '4': 'a', '5': 's', '7': 't', '|': 'l', i: 'l',
  // Cyrillic and Greek letters that look Latin
  'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'х': 'x', 'у': 'y', 'і': 'l', 'ј': 'j', 'ѕ': 's', 'к': 'k', 'м': 'm', 'т': 't', 'в': 'b', 'н': 'h',
  'α': 'a', 'ο': 'o', 'ρ': 'p', 'ν': 'v', 'κ': 'k', 'ι': 'l', 'τ': 't', 'χ': 'x',
}

/** A name reduced to how it looks: 'M4X', 'max', 'Mах' (Cyrillic а) and 'M a x' all give 'max'. */
export function nameKey(name: string): string {
  let s = name.normalize('NFKC').toLowerCase().replace(/[\s\p{P}\p{S}\p{Cf}]/gu, (c) => (c === '|' ? c : ''))
  s = [...s].map((c) => SWAP[c] ?? c).join('')
  return s.replace(/rn/g, 'm').replace(/vv/g, 'w')
}

/** How many of these names look like `name` (itself included when it is in the list). */
export function sameLooking(name: string, names: Iterable<string>): number {
  const k = nameKey(name)
  if (!k) return 0
  let n = 0
  for (const x of names) if (nameKey(x) === k) n++
  return n
}

/** The friend this account's name imitates (a friend with a look-alike name and another account), if any. */
export function imitatedFriend(account: string, name: string, friends: Iterable<{ account: string; name: string; state: string }>): string | null {
  const k = nameKey(name)
  if (!k) return null
  for (const f of friends) if (f.state === 'friend' && f.account !== account && nameKey(f.name) === k) return f.name
  return null
}
