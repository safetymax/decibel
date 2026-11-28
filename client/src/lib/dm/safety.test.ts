import { describe, expect, it } from 'vitest'
import { safetyNumber } from './safety'

describe('safetyNumber', () => {
  it('is the same on both sides and 6 groups of 5 digits', () => {
    expect(safetyNumber('db1-alice', 'db1-bob')).toBe(safetyNumber('db1-bob', 'db1-alice'))
    expect(safetyNumber('db1-alice', 'db1-bob')).toMatch(/^(\d{5} ){5}\d{5}$/)
  })
  it('differs for another account', () => {
    expect(safetyNumber('db1-alice', 'db1-eve')).not.toBe(safetyNumber('db1-alice', 'db1-bob'))
  })
})
