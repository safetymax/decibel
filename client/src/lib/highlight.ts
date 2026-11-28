/** Tiny syntax highlighter for ``` code blocks: splits code into tokens (keyword, string, comment,
 *  number, function name, plain). No HTML is produced; the view renders tokens as text spans.
 *  Unknown or missing languages stay plain (better than guessing wrong). */
export type TokKind = 'kw' | 'str' | 'com' | 'num' | 'fn' | 'lit' | 'plain'
export type Tok = { k: TokKind; v: string }

type Lang = { kw: string[]; lit?: string[]; line?: string[]; block?: [string, string][]; quotes: string[]; fn?: boolean }

const C_LIKE = { line: ['//'], block: [['/*', '*/']] as [string, string][], fn: true }
const LANGS: Record<string, Lang> = {
  js: { ...C_LIKE, quotes: ['"', "'", '`'], kw: 'async await break case catch class const continue default delete do else export extends finally for from function if import in instanceof let new of return static super switch this throw try typeof var void while with yield type interface enum implements as'.split(' '), lit: ['true', 'false', 'null', 'undefined', 'NaN'] },
  py: { line: ['#'], quotes: ['"""', "'''", '"', "'"], fn: true, kw: 'and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield match case'.split(' '), lit: ['True', 'False', 'None', 'self'] },
  rust: { ...C_LIKE, quotes: ['"'], kw: 'as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait type unsafe use where while'.split(' '), lit: ['true', 'false', 'None', 'Some', 'Ok', 'Err'] },
  go: { ...C_LIKE, quotes: ['"', '`'], kw: 'break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var'.split(' '), lit: ['true', 'false', 'nil', 'iota'] },
  c: { ...C_LIKE, quotes: ['"', "'"], kw: 'auto break case char const continue default do double else enum extern float for goto if inline int long register return short signed sizeof static struct switch typedef union unsigned void volatile while class public private protected virtual namespace using template typename new delete bool string var foreach in out ref override'.split(' '), lit: ['true', 'false', 'NULL', 'nullptr', 'null'] },
  java: { ...C_LIKE, quotes: ['"', "'"], kw: 'abstract boolean break byte case catch char class const continue default do double else enum extends final finally float for if implements import instanceof int interface long new package private protected public return short static super switch this throw throws try void volatile while var record'.split(' '), lit: ['true', 'false', 'null'] },
  sh: { line: ['#'], quotes: ['"', "'"], kw: 'if then else elif fi for in do done while until case esac function return local export echo exit set unset source cd sudo'.split(' '), lit: ['true', 'false'] },
  lua: { line: ['--'], quotes: ['"', "'"], fn: true, kw: 'and break do else elseif end for function goto if in local not or repeat return then until while'.split(' '), lit: ['true', 'false', 'nil'] },
  sql: { line: ['--'], block: [['/*', '*/']], quotes: ["'", '"'], kw: 'select from where insert into values update set delete create table drop alter add index on join left right inner outer group by order having limit offset as and or not null is in like distinct union primary key foreign references default begin commit rollback'.split(' ') },
  toml: { line: ['#'], quotes: ['"""', '"', "'"], kw: [], lit: ['true', 'false'] },
  json: { quotes: ['"'], kw: [], lit: ['true', 'false', 'null'] },
  css: { block: [['/*', '*/']], quotes: ['"', "'"], kw: ['@media', '@import', '@keyframes', '!important'] },
}
const ALIAS: Record<string, string> = {
  javascript: 'js', ts: 'js', typescript: 'js', jsx: 'js', tsx: 'js', mjs: 'js', svelte: 'js',
  python: 'py', rs: 'rust', golang: 'go', cpp: 'c', 'c++': 'c', h: 'c', hpp: 'c', cs: 'c', csharp: 'c',
  kotlin: 'java', kt: 'java', bash: 'sh', shell: 'sh', zsh: 'sh', console: 'sh', ini: 'toml', yaml: 'toml', yml: 'toml',
  json5: 'json', scss: 'css',
}

export function langOf(name: string): Lang | null {
  const n = name.toLowerCase()
  return LANGS[n] ?? LANGS[ALIAS[n] ?? ''] ?? null
}

/** Tokens for a code block. Concatenating all `v` gives back the input exactly. */
export function highlight(code: string, lang: string): Tok[] {
  const L = langOf(lang)
  if (!L || code.length > 20000) return [{ k: 'plain', v: code }]
  // SQL keywords are case-insensitive; the others are not.
  const ci = L === LANGS.sql
  const kw = new Set(ci ? L.kw.map((k) => k.toLowerCase()) : L.kw)
  const lit = new Set(L.lit ?? [])
  const out: Tok[] = []
  const push = (k: TokKind, v: string) => {
    if (!v) return
    const last = out[out.length - 1]
    if (last && last.k === k) last.v += v
    else out.push({ k, v })
  }
  let i = 0
  while (i < code.length) {
    const rest = code.slice(i, i + 3)
    // Comments
    const lc = L.line?.find((p) => code.startsWith(p, i))
    if (lc) {
      const end = code.indexOf('\n', i)
      const j = end < 0 ? code.length : end
      push('com', code.slice(i, j)); i = j; continue
    }
    const bc = L.block?.find(([a]) => code.startsWith(a, i))
    if (bc) {
      const end = code.indexOf(bc[1], i + bc[0].length)
      const j = end < 0 ? code.length : end + bc[1].length
      push('com', code.slice(i, j)); i = j; continue
    }
    // Strings (longest quote first: """ before ")
    const q = L.quotes.find((p) => rest.startsWith(p))
    if (q) {
      let j = i + q.length
      while (j < code.length && !code.startsWith(q, j)) {
        if (code[j] === '\\') j++
        else if (q.length === 1 && q !== '`' && code[j] === '\n') break
        j++
      }
      j = Math.min(code.length, j + (code.startsWith(q, j) ? q.length : 0))
      push('str', code.slice(i, j)); i = j; continue
    }
    const ch = code[i]
    // Numbers (not inside words)
    if (/[0-9]/.test(ch) && !/[\w$]/.test(code[i - 1] ?? '')) {
      const m = code.slice(i).match(/^(0x[0-9a-fA-F_]+|[0-9][0-9_]*(\.[0-9_]+)?([eE][+-]?[0-9]+)?)[a-zA-Z0-9]*/)!
      push('num', m[0]); i += m[0].length; continue
    }
    // Words: keyword, literal, function call, or plain
    if (/[A-Za-z_$@!]/.test(ch)) {
      const dashed = L === LANGS.css || L === LANGS.sh
      const m = code.slice(i).match(dashed ? /^[@!]?[A-Za-z_$][\w$-]*/ : /^[A-Za-z_$][\w$]*/)
      const word = m ? m[0] : ch
      const key = ci ? word.toLowerCase() : word
      if (kw.has(key)) push('kw', word)
      else if (lit.has(word)) push('lit', word)
      else if (L.fn && /^\s*\(/.test(code.slice(i + word.length))) push('fn', word)
      else push('plain', word)
      i += word.length; continue
    }
    push('plain', ch); i++
  }
  return out
}
