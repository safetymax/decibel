// Release notes for GitHub from client/src/lib/changelog.ts (the same text the app's "What's new" shows).
// Usage: node tools/release-notes.mjs <version>  -> markdown on stdout (empty if the version has no entry).
import { readFileSync } from 'node:fs'
const ver = process.argv[2]
const src = readFileSync(new URL('../client/src/lib/changelog.ts', import.meta.url), 'utf8')
const start = src.indexOf('CHANGELOG: Release[] = ') + 'CHANGELOG: Release[] = '.length
const end = src.indexOf('\n]\n', start) + 2 // the array closes on its own line
const CHANGELOG = new Function('return ' + src.slice(start, end))()
const r = CHANGELOG.find((x) => x.version === ver)
if (!r) process.exit(0)
const out = []
if (r.title) out.push(`## ${r.title}`, '')
for (const h of r.highlights ?? []) out.push(`- **${h.title}**: ${h.text}`)
if (r.highlights?.length && r.changes.length) out.push('')
for (const c of r.changes) out.push(`- ${c}`)
// A small moth per release (Max 2026-11-26): the pose from the changelog, waving for big ones, perched otherwise.
// The picture comes from the website (site/public/moth, made by tools/moth/gen.mjs); Dev News shows its own copy.
const pose = r.moth ?? (r.big ? 'hello' : 'perched')
out.push('', `<img src="https://decibelchat.de/moth/${pose}.svg" width="72" height="72" alt="moth:${pose}">`)
// GitHub turns @word into a mention of that account ("@everyone" is a real user): keep them as code.
console.log(out.join('\n').replace(/(^|[^`\w])@([A-Za-z0-9-]+)/g, '$1`@$2`'))
