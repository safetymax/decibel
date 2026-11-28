import { describe, expect, it } from 'vitest'
import { joinStatus } from './join-status'

describe('joinStatus', () => {
  it('explains a fingerprint mismatch while joining', () => {
    const s = joinStatus('fp_mismatch', null, { pinned: 'A'.repeat(32), got: 'B'.repeat(32) })
    expect(s.blocking).toBe(true)
    expect(s.text).toMatch(/different key/)
  })
  it('maps known errors to plain text', () => {
    expect(joinStatus('error', { code: 'bad_password' }, null).text).toBe('Wrong server password.')
    expect(joinStatus('error', { code: 'weird', msg: 'boom' }, null).text).toBe('boom')
  })
  it('shows progress states', () => {
    expect(joinStatus('verifying', null, null).text).toMatch(/identity/)
    expect(joinStatus('ready', null, null).text).toBe('')
  })
})
