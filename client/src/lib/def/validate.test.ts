import { describe, expect, it } from 'vitest'
import defVec from '../../../../shared/vectors/def.json'
import profVec from '../../../../shared/vectors/profiles.json'
import { canonicalJSON, validateDEF } from './validate'

describe('DEF vectors', () => {
  for (const c of defVec.cases) {
    it(c.name, () => {
      const r = validateDEF(c.def)
      expect(r.ok ? null : r.error).toBe(c.error)
    })
  }
})

describe('canonicalJSON', () => {
  it('reproduces the signed profile text', () => {
    const doc = profVec.cases[0].doc
    expect(canonicalJSON(JSON.parse(doc))).toBe(doc)
  })
  it('rejects floats', () => {
    expect(() => canonicalJSON({ a: 1.5 })).toThrow()
  })
})
