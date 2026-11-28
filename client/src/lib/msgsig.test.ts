import { describe, expect, it } from 'vitest'
import vector from './testdata-msgsig.json'
import { checkSig, payload, serverBody, signFields, sigState } from './msgsig'
import { keyPairFromSeed } from './crypto/keys'
import { accountToken } from './crypto/ident'

const fields = (f: typeof vector.fields) => ({ edit: f.Edit, fp: f.FP, channel: f.Channel, thread: f.Thread, nonce: f.Nonce, at: f.At, replyTo: f.ReplyTo, hashes: f.Hashes, body: f.Body })
const hexb = (h: string) => Uint8Array.from(h.match(/../g)!.map((x) => parseInt(x, 16)))

describe('message signatures', () => {
  const k = keyPairFromSeed(new Uint8Array(32))
  const me = accountToken(k.pub)
  it('matches the Go vector', () => {
    expect(new TextDecoder().decode(payload(fields(vector.fields)))).toBe(vector.payload)
    expect(me).toBe(accountToken(hexb(vector.pub)))
    expect(signFields(k, fields(vector.fields))).toBe(vector.sig)
    expect(checkSig(me, vector.sig, fields(vector.fields))).toBe(true)
    expect(checkSig(me, vector.sig, { ...fields(vector.fields), body: 'changed' })).toBe(false)
  })
  it('mirrors the server text rules', () => {
    expect(serverBody('hi <@everyone> \n\t', false)).toBe('hi @everyone')
    expect(serverBody('hi <@here>', true)).toBe('hi <@here>')
  })
  it('decides what a message shows', () => {
    const base = { id: 5, channel_id: 3, author: me, body: 'hey', reply_to: null, edited_at: 0, created_at: 2000, attachments: [] }
    const sig = signFields(k, { fp: 'FP', channel: 3, nonce: '00112233445566778899aabbccddeeff', at: 1, body: 'hey' })
    expect(sigState({ ...base, sig }, 'FP', 0)).toBe('ok')
    expect(sigState({ ...base, sig, body: 'hey!' }, 'FP', 0)).toBe('bad')
    expect(sigState({ ...base, sig }, 'OTHER', 0)).toBe('bad')
    expect(sigState(base, 'FP', 1000)).toBe('unsigned') // a signer's message without signature
    expect(sigState(base, 'FP', 3000)).toBe('none') // older than their first signed one
    expect(sigState(base, 'FP', 0)).toBe('none') // never signs (bot, older app)
    expect(sigState({ ...base, webhook: 'CI' }, 'FP', 1000)).toBe('none')
  })
})
