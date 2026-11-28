import { describe, it, expect } from 'vitest'
import { highlight } from './highlight'

const join = (t: { v: string }[]) => t.map((x) => x.v).join('')
const kinds = (code: string, lang: string) => highlight(code, lang).filter((t) => t.k !== 'plain').map((t) => `${t.k}:${t.v}`)

describe('highlight', () => {
  it('round-trips the exact text for every language', () => {
    const samples: [string, string][] = [
      ['js', 'const a = "x" // hi\nfoo(1.5e3, `t ${a}`) /* b */ x-1'],
      ['py', 'def f(x):\n    return """doc""" if x else None  # c'],
      ['rust', 'fn main() { let s = "a\\"b"; println!("{}", s); }'],
      ['sql', "SELECT * FROM users WHERE name = 'max' -- c"],
      ['css', '.a { margin: 0 !important; } /* c */'],
      ['nope', 'whatever <b>'],
    ]
    for (const [lang, code] of samples) expect(join(highlight(code, lang))).toBe(code)
  })
  it('finds keywords, strings, comments, numbers and calls', () => {
    expect(kinds('const a = "x" // hi\nfoo(42)', 'ts')).toEqual(['kw:const', 'str:"x"', 'com:// hi', 'fn:foo', 'num:42'])
    expect(kinds('x-1', 'js')).toEqual(['num:1'])
    expect(kinds("select 'a' FROM t", 'sql')).toEqual(['kw:select', "str:'a'", 'kw:FROM'])
    expect(kinds('return None # done', 'python')).toEqual(['kw:return', 'lit:None', 'com:# done'])
  })
  it('unknown or missing language stays plain', () => {
    expect(highlight('if (x) {}', '')).toEqual([{ k: 'plain', v: 'if (x) {}' }])
    expect(highlight('if (x) {}', 'brainfuck')).toEqual([{ k: 'plain', v: 'if (x) {}' }])
  })
  it('an unclosed string or comment runs to the end without losing text', () => {
    expect(join(highlight('a = "open\nnext', 'js'))).toBe('a = "open\nnext')
    expect(join(highlight('/* never closed', 'js'))).toBe('/* never closed')
  })
})
