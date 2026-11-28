import { describe, expect, it } from 'vitest'
import { parseInvite } from './invite'

const FP = '56475AA75463474C0285DF5DBF2BCAB7'

describe('parseInvite', () => {
  it('parses decibel:// links', () => {
    expect(parseInvite(`decibel://box.ts.net:7700/?fp=${FP}&i=abc123`)).toEqual({ host: 'box.ts.net', port: 7700, fp: FP, code: 'abc123', setup: undefined })
  })
  it('parses setup links', () => {
    expect(parseInvite(`decibel://1.2.3.4:7700/?fp=${FP.toLowerCase()}&i=&s=01234567`)).toMatchObject({ code: undefined, setup: '01234567', fp: FP })
  })
  it('parses https join links', () => {
    expect(parseInvite(`https://box.ts.net:7700/join/abc123#fp=${FP}`)).toMatchObject({ host: 'box.ts.net', port: 7700, code: 'abc123', fp: FP })
  })
  it('keeps an explicit port 443', () => {
    expect(parseInvite(`decibel://box:443/?fp=${FP}&i=x`).port).toBe(443)
  })
  it('defaults the port', () => {
    expect(parseInvite(`decibel://box/?fp=${FP}&i=x`).port).toBe(7700)
  })
  it('rejects missing or malformed fingerprints', () => {
    expect(() => parseInvite('decibel://box:7700/?i=abc')).toThrow(/fingerprint/)
    expect(() => parseInvite('decibel://box:7700/?fp=1234&i=abc')).toThrow(/fingerprint/)
    expect(() => parseInvite('hello there')).toThrow()
  })
})
