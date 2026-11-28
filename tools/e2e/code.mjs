// Code blocks: syntax colors, language label, Copy button. Run via tools/e2e/voice.sh <out> tools/e2e/code.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const watchdog = setTimeout(() => { console.log(JSON.stringify({ ok: false, errs: ['watchdog'] })); process.exit(1) }, 60000)
const ctx = await b.newContext({ viewport: { width: 1200, height: 760 }, permissions: ['clipboard-read', 'clipboard-write'] })
const p = await ctx.newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await p.getByRole('button', { name: 'general' }).click()
const code = '```js\n// start the server\nconst port = 7700\nlisten(port, "0.0.0.0")\n```'
await p.evaluate(async (t) => { const s = window.decibel.app.active; await s.send(s.channels.find((c) => c.name === 'general').id, t) }, code)
await p.locator('.codeblock').first().waitFor({ timeout: 10000 })
const spans = await p.$$eval('.codeblock .t-kw, .codeblock .t-com, .codeblock .t-num, .codeblock .t-str, .codeblock .t-fn', (e) => e.map((x) => [...x.classList].find((c) => c.startsWith('t-')) + ':' + x.textContent))
const lang = await p.locator('.codeblock .cb-lang').first().textContent()
await p.locator('.codeblock .cb-copy').first().click()
await p.waitForTimeout(200)
const clip = await p.evaluate(() => navigator.clipboard.readText())
const label = await p.locator('.codeblock .cb-copy').first().textContent()
await p.locator('.codeblock').first().screenshot({ path: out + '/codeblock.png' })
const want = ['t-com:// start the server', 't-kw:const', 't-num:7700', 't-fn:listen', 't-str:"0.0.0.0"']
const ok = want.every((w) => spans.includes(w)) && lang === 'js' && clip.startsWith('// start the server') && label === 'Copied' && !errs.length
console.log(JSON.stringify({ ok, spans, lang, label, errs }))
clearTimeout(watchdog); await b.close(); process.exit(ok ? 0 : 1)
