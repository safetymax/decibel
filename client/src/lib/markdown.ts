// A small, safe markdown subset parsed to an AST. The UI renders the AST with
// Svelte text nodes, so user text can never become HTML.

import { isMothReaction } from './mothreact'

export type MdNode =
  | { type: 'text'; text: string }
  | { type: 'br' }
  | { type: 'code'; text: string }
  | { type: 'pre'; lang: string; text: string }
  | { type: 'a'; href: string; text: string }
  | { type: 'emoji'; name: string }
  /** a built-in moth emote (lib/mothreact.ts), e.g. ':moth-hi:' */
  | { type: 'moth'; token: string }
  | { type: 'mention'; token: string }
  | { type: 'channel'; id: number }
  | { type: 'b' | 'i' | 'spoiler' | 'quote'; children: MdNode[] }

export interface MdOptions { emoji?: Set<string> }

type Rule = { re: RegExp; make: (m: RegExpExecArray, o: MdOptions) => MdNode | null }

const rules: Rule[] = [
  { re: /`([^`\n]+)`/y, make: (m) => ({ type: 'code', text: m[1] }) },
  { re: /\*\*(.+?)\*\*/y, make: (m, o) => ({ type: 'b', children: inline(m[1], o) }) },
  { re: /\|\|(.+?)\|\|/y, make: (m, o) => ({ type: 'spoiler', children: inline(m[1], o) }) },
  { re: /\*([^*\s][^*]*?)\*/y, make: (m, o) => ({ type: 'i', children: inline(m[1], o) }) },
  { re: /<#(\d{1,15})>/y, make: (m) => ({ type: 'channel', id: Number(m[1]) }) },
  { re: /<@(db1-[a-z2-7]{52}|everyone|here)>/y, make: (m) => ({ type: 'mention', token: m[1] }) },
  { re: /:(moth-[a-z]{1,16}):/y, make: (m) => (isMothReaction(m[0]) ? { type: 'moth', token: m[0] } : null) },
  { re: /:([a-z0-9_]{2,32}):/y, make: (m, o) => (o.emoji?.has(m[1]) ? { type: 'emoji', name: m[1] } : null) },
]

/** @everyone / @here in a message body (only kept by the server when the author may use them). */
export const massMention = (body: string) => body.includes('<@everyone>') || body.includes('<@here>')

/** Typed "#name" of an existing channel becomes a channel tag (names are lowercase-with-dashes). */
export function tokenizeChannels(text: string, chans: { id: number; name: string }[]) {
  return text.replace(/(^|\s)#([a-z0-9_-]{1,64})(?=$|[\s.,!?:;)])/g, (all, pre, name) => {
    const c = chans.find((x) => x.name === name)
    return c ? `${pre}<#${c.id}>` : all
  })
}

/** Message text for previews and notifications: tags become readable names. */
export function plainTags(body: string, chanName: (id: number) => string | undefined) {
  return body.replace(/<#(\d{1,15})>/g, (_, id) => '#' + (chanName(Number(id)) ?? 'deleted-channel')).replace(/<@(everyone|here)>/g, '@$1')
}

/** Typed "@everyone" / "@here" become mention tokens (when the author may use them). */
export function tokenizeMass(text: string) { return text.replace(/(^|\s)@(everyone|here)(?=$|[\s.,!?:;])/g, '$1<@$2>') }

const LINK = /https?:\/\/[^\s<>]+/y

function push(out: MdNode[], n: MdNode) {
  const last = out[out.length - 1]
  if (n.type === 'text' && last?.type === 'text') last.text += n.text
  else out.push(n)
}

function inline(s: string, o: MdOptions): MdNode[] {
  const out: MdNode[] = []
  let i = 0
  outer: while (i < s.length) {
    const prev = i === 0 ? ' ' : s[i - 1]
    if (/[\s(]/.test(prev)) {
      LINK.lastIndex = i
      const lm = LINK.exec(s)
      if (lm) {
        const url = lm[0].replace(/[.,!?;:)\]'"]+$/, '')
        push(out, { type: 'a', href: url, text: url })
        i += url.length
        continue
      }
    }
    for (const r of rules) {
      r.re.lastIndex = i
      const m = r.re.exec(s)
      if (m) {
        const n = r.make(m, o)
        if (n) {
          push(out, n)
          i += m[0].length
          continue outer
        }
      }
    }
    push(out, { type: 'text', text: s[i] })
    i++
  }
  return out
}

export function parseMarkdown(src: string, o: MdOptions = {}): MdNode[] {
  const out: MdNode[] = []
  const lines = src.split('\n')
  let prevInline = false
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const fence = line.match(/^```(\w*)\s*$/)
    if (fence) {
      const body: string[] = []
      let j = i + 1
      while (j < lines.length && !/^```\s*$/.test(lines[j])) body.push(lines[j++])
      if (j < lines.length) {
        out.push({ type: 'pre', lang: fence[1], text: body.join('\n') })
        i = j
        prevInline = false
        continue
      }
    }
    if (line.startsWith('> ') || line === '>') {
      out.push({ type: 'quote', children: inline(line.slice(2), o) })
      prevInline = false
      continue
    }
    if (prevInline) out.push({ type: 'br' })
    for (const n of inline(line, o)) push(out, n)
    prevInline = true
  }
  return out
}
