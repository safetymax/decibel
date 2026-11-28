import { describe, expect, it } from 'vitest'
import { imitatedFriend, nameKey, sameLooking } from './lookalike'

describe('look-alike names', () => {
  it('sees through digits, spaces, case and foreign letters', () => {
    for (const n of ['Max', 'M4X', 'm a x', 'Mах' /* Cyrillic а */, 'MAX.', 'M​ax']) expect(nameKey(n), n).toBe('max')
    expect(nameKey('Bill')).toBe(nameKey('BiII'))
    expect(nameKey('rnoth')).toBe(nameKey('moth'))
    expect(nameKey('Alice')).not.toBe(nameKey('Alicia'))
  })
  it('counts members that look the same', () => {
    expect(sameLooking('Max', ['Max', 'M4x', 'Alice'])).toBe(2)
    expect(sameLooking('Alice', ['Max', 'Alice'])).toBe(1)
  })
  it('finds the friend someone imitates', () => {
    const friends = [{ account: 'A', name: 'Sarah', state: 'friend' }, { account: 'B', name: 'Tom', state: 'outgoing' }]
    expect(imitatedFriend('X', 'S4rah', friends)).toBe('Sarah')
    expect(imitatedFriend('A', 'Sarah', friends)).toBeNull() // the real one
    expect(imitatedFriend('X', 'Tom', friends)).toBeNull() // not a friend yet
  })
})
