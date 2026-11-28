import { describe, expect, it } from 'vitest'
import { parseMarkdown, type MdNode } from './markdown'

const text = (nodes: MdNode[]): string => nodes.map((n) => ('text' in n && n.text) || ('children' in n ? text(n.children) : '')).join('')

describe('markdown', () => {
  it('keeps html as literal text', () => {
    const n = parseMarkdown('<b>hi</b><script>x</script>')
    expect(n).toEqual([{ type: 'text', text: '<b>hi</b><script>x</script>' }])
  })
  it('bold, italic, code', () => {
    expect(parseMarkdown('**a** *b* `c`')).toEqual([
      { type: 'b', children: [{ type: 'text', text: 'a' }] }, { type: 'text', text: ' ' },
      { type: 'i', children: [{ type: 'text', text: 'b' }] }, { type: 'text', text: ' ' },
      { type: 'code', text: 'c' },
    ])
  })
  it('code spans are not parsed further', () => {
    expect(parseMarkdown('`**x**`')).toEqual([{ type: 'code', text: '**x**' }])
  })
  it('code blocks', () => {
    expect(parseMarkdown('```js\nlet a = 1\n```')).toEqual([{ type: 'pre', lang: 'js', text: 'let a = 1' }])
  })
  it('renders spoilers', () => {
    expect(parseMarkdown('||secret||')).toEqual([{ type: 'spoiler', children: [{ type: 'text', text: 'secret' }] }])
  })
  it('only http(s) links become links', () => {
    expect(parseMarkdown('see https://ex.com/a?b=1 now')).toEqual([
      { type: 'text', text: 'see ' }, { type: 'a', href: 'https://ex.com/a?b=1', text: 'https://ex.com/a?b=1' }, { type: 'text', text: ' now' },
    ])
    expect(text(parseMarkdown('javascript:alert(1)'))).toBe('javascript:alert(1)')
    expect(parseMarkdown('javascript:alert(1)').some((n) => n.type === 'a')).toBe(false)
  })
  it('quotes and line breaks', () => {
    expect(parseMarkdown('> hi\nthere')).toEqual([
      { type: 'quote', children: [{ type: 'text', text: 'hi' }] }, { type: 'text', text: 'there' },
    ])
    expect(parseMarkdown('a\nb')).toEqual([{ type: 'text', text: 'a' }, { type: 'br' }, { type: 'text', text: 'b' }])
  })
  it('custom emoji and mentions', () => {
    const tok = 'db1-' + 'a'.repeat(52)
    expect(parseMarkdown(`hi :pog: <@${tok}>`, { emoji: new Set(['pog']) })).toEqual([
      { type: 'text', text: 'hi ' }, { type: 'emoji', name: 'pog' }, { type: 'text', text: ' ' }, { type: 'mention', token: tok },
    ])
    expect(parseMarkdown(':nope:', { emoji: new Set() })).toEqual([{ type: 'text', text: ':nope:' }])
  })
})

import { massMention, tokenizeMass } from './markdown'
describe('@everyone / @here', () => {
  it('turns typed words into tokens, not inside other words or emails', () => {
    expect(tokenizeMass('@everyone raid at 8, @here too')).toBe('<@everyone> raid at 8, <@here> too')
    expect(tokenizeMass('mail me@everyone.org or @everyones')).toBe('mail me@everyone.org or @everyones')
  })
  it('parses the tokens as mentions', () => {
    expect(parseMarkdown('<@here> hi')[0]).toEqual({ type: 'mention', token: 'here' })
    expect(massMention('hi <@everyone>')).toBe(true)
    expect(massMention('hi @everyone')).toBe(false)
  })
})

import { tokenizeChannels } from './markdown'
describe('channel tags', () => {
  const chans = [{ id: 3, name: 'general' }, { id: 7, name: 'dev-news' }]
  it('parses <#id> and links typed names of existing channels only', () => {
    expect(parseMarkdown('see <#7>')[1]).toEqual({ type: 'channel', id: 7 })
    expect(tokenizeChannels('#general and #dev-news, not #nope or a#general', chans)).toBe('<#3> and <#7>, not #nope or a#general')
  })
})

describe('moth emotes in text', () => {
  it('turns :moth-hi: into a moth node, unknown moth names stay text', async () => {
    const { parseMarkdown } = await import('./markdown')
    expect(parseMarkdown('hey :moth-hi: there')).toEqual([{ type: 'text', text: 'hey ' }, { type: 'moth', token: ':moth-hi:' }, { type: 'text', text: ' there' }])
    expect(parseMarkdown(':moth-nope:')).toEqual([{ type: 'text', text: ':moth-nope:' }])
  })
})
