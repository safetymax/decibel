import { describe, it, expect } from 'vitest'
import { safeRoles, togglePick, obProblem, emptyQuestion, obId, type ObQuestion } from './onboarding'

const q = (multi: boolean): ObQuestion => ({ id: 'q', title: 'T', multi, options: [{ id: 'a', label: 'A', role_id: '0' }, { id: 'b', label: 'B', role_id: '0' }] })

describe('welcome questions', () => {
  it('offers only roles without moderation rights', () => {
    const roles = [{ id: 0, name: 'everyone', color: '', position: 0, perms: '1' }, { id: 1, name: 'mc', color: '', position: 1, perms: '1' }, { id: 2, name: 'mod', color: '', position: 2, perms: String(1 << 5) }]
    expect(safeRoles(roles).map((r) => r.name)).toEqual(['mc'])
  })
  it('single choice keeps one pick, multi keeps all', () => {
    expect(togglePick(['a'], q(false), 'b')).toEqual(['b'])
    expect(togglePick(['a', 'z'], q(false), 'b')).toEqual(['z', 'b'])
    expect(togglePick(['a'], q(true), 'b')).toEqual(['a', 'b'])
    expect(togglePick(['a', 'b'], q(true), 'a')).toEqual(['b'])
  })
  it('explains what is missing before saving', () => {
    expect(obProblem({ enabled: true, welcome: '', questions: [] })).toMatch(/Add a question/)
    expect(obProblem({ enabled: true, welcome: '', questions: [emptyQuestion()] })).toMatch(/needs a title/)
    expect(obProblem({ enabled: true, welcome: '', questions: [q(true)] })).toBe('')
  })
  it('makes ids the server accepts', () => { for (let i = 0; i < 50; i++) expect(obId()).toMatch(/^[a-z0-9]{1,16}$/) })
})
