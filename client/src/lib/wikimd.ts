/** Wiki pages: block-level Markdown (headings, lists, rules, code, quotes, paragraphs) on top of the
 *  chat's safe inline parser (lib/markdown.ts). Rendered as Svelte nodes, never as HTML.
 *  Pure (vitest wikimd.test.ts). */
import { parseMarkdown, type MdNode, type MdOptions } from './markdown'

export type WikiBlock =
  | { type: 'h'; level: 1 | 2 | 3; nodes: MdNode[]; id: string }
  | { type: 'p'; nodes: MdNode[] }
  | { type: 'ul' | 'ol'; items: MdNode[][] }
  | { type: 'pre'; lang: string; text: string }
  | { type: 'quote'; nodes: MdNode[] }
  | { type: 'hr' }

const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 60) || 'section'

export function parseWiki(src: string, o: MdOptions = {}): WikiBlock[] {
  const out: WikiBlock[] = []
  const lines = src.replace(/\r\n?/g, '\n').split('\n')
  const ids = new Map<string, number>()
  let para: string[] = []
  const flush = () => { if (para.length) { out.push({ type: 'p', nodes: parseMarkdown(para.join('\n'), o) }); para = [] } }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const fence = /^```(\w*)\s*$/.exec(line)
    if (fence) {
      flush()
      const body: string[] = []
      let j = i + 1
      while (j < lines.length && !/^```\s*$/.test(lines[j])) body.push(lines[j++])
      out.push({ type: 'pre', lang: fence[1], text: body.join('\n') })
      i = j
      continue
    }
    const h = /^(#{1,3})\s+(.+)$/.exec(line)
    if (h) {
      flush()
      const base = slug(h[2]), n = ids.get(base) ?? 0
      ids.set(base, n + 1)
      out.push({ type: 'h', level: h[1].length as 1 | 2 | 3, nodes: parseMarkdown(h[2].trim(), o), id: n ? `${base}-${n + 1}` : base })
      continue
    }
    if (/^\s*(---|\*\*\*)\s*$/.test(line)) { flush(); out.push({ type: 'hr' }); continue }
    const li = /^\s*([-*]|\d{1,3}[.)])\s+(.*)$/.exec(line)
    if (li) {
      flush()
      const kind = /\d/.test(li[1]) ? 'ol' : 'ul'
      const items: MdNode[][] = [parseMarkdown(li[2], o)]
      while (i + 1 < lines.length) {
        const m = /^\s*([-*]|\d{1,3}[.)])\s+(.*)$/.exec(lines[i + 1])
        if (!m || (/\d/.test(m[1]) ? 'ol' : 'ul') !== kind) break
        items.push(parseMarkdown(m[2], o)); i++
      }
      out.push({ type: kind, items })
      continue
    }
    const q = /^>\s?(.*)$/.exec(line)
    if (q) {
      flush()
      const body = [q[1]]
      while (i + 1 < lines.length && /^>\s?/.test(lines[i + 1])) body.push(lines[++i].replace(/^>\s?/, ''))
      out.push({ type: 'quote', nodes: parseMarkdown(body.join('\n'), o) })
      continue
    }
    if (!line.trim()) { flush(); continue }
    para.push(line)
  }
  flush()
  return out
}

/** Headings for the page's contents list (only when there are a few). */
export function outline(blocks: WikiBlock[]): { level: number; id: string; text: string }[] {
  const text = (ns: MdNode[]): string => ns.map((n) => ('text' in n ? n.text : 'children' in n ? text(n.children) : '')).join('')
  return blocks.flatMap((b) => (b.type === 'h' ? [{ level: b.level, id: b.id, text: text(b.nodes) }] : []))
}
