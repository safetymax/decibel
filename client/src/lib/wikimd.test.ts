import { describe, it, expect } from 'vitest'
import { parseWiki, outline } from './wikimd'

describe('wiki markdown', () => {
  it('parses blocks', () => {
    const b = parseWiki('# Rules\nBe **nice**.\nNo spam.\n\n- one\n- two\n1. first\n---\n> quoted\n```js\nlet x = 1\n```\n## Rules')
    expect(b.map((x) => x.type)).toEqual(['h', 'p', 'ul', 'ol', 'hr', 'quote', 'pre', 'h'])
    expect((b[2] as any).items).toHaveLength(2)
    expect((b[6] as any).text).toBe('let x = 1')
    expect(outline(b).map((h) => h.id)).toEqual(['rules', 'rules-2'])
  })
  it('never makes HTML: tags stay text', () => {
    const b = parseWiki('<script>alert(1)</script>')
    expect(b).toEqual([{ type: 'p', nodes: [{ type: 'text', text: '<script>alert(1)</script>' }] }])
  })
  it('handles an unclosed code fence and CRLF', () => {
    expect(parseWiki('```\na\r\nb').at(-1)).toEqual({ type: 'pre', lang: '', text: 'a\nb' })
  })
})
