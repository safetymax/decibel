// YouTube link cards: a link shows a card (title + thumbnail via the server's preview proxy), the
// browser contacts no YouTube address before play, and play loads the youtube-nocookie player.
// Needs internet (the server asks YouTube's oEmbed). Run via tools/e2e/voice.sh <out> tools/e2e/youtube.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const watchdog = setTimeout(() => { console.log(JSON.stringify({ ok: false, errs: ['watchdog'] })); process.exit(1) }, 60000)
const p = await (await b.newContext({ viewport: { width: 1200, height: 800 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
const ytRequests = []
p.on('request', (r) => { if (/youtube|ytimg|googlevideo/.test(new URL(r.url()).hostname)) ytRequests.push(r.url()) })
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await p.evaluate(() => window.decibel.app.active.conn.request('server.config.set', { patch: { chat: { link_previews: true } } }))
await p.getByRole('button', { name: 'general' }).click()
await p.evaluate(async () => { const s = window.decibel.app.active; await s.send(s.channels.find((c) => c.name === 'general').id, 'watch this https://www.youtube.com/watch?v=jNQXAC9IVRw') })
await p.locator('[data-testid="yt-card"]').waitFor({ timeout: 20000 })
await p.waitForTimeout(800)
const title = await p.locator('[data-testid="yt-card"] .title').textContent()
const beforePlay = ytRequests.length
const iframesBefore = await p.locator('[data-testid="yt-card"] iframe').count()
await p.locator('[data-testid="yt-card"] .thumb').click()
await p.locator('[data-testid="yt-card"] iframe').waitFor({ timeout: 8000 })
const src = await p.locator('[data-testid="yt-card"] iframe').getAttribute('src')
await p.screenshot({ path: out + '/youtube.png' })
const ok = !!title && beforePlay === 0 && iframesBefore === 0 && /^https:\/\/www\.youtube-nocookie\.com\/embed\/jNQXAC9IVRw/.test(src ?? '') && !errs.length
console.log(JSON.stringify({ ok, title, beforePlay, iframesBefore, src, errs }))
clearTimeout(watchdog); await b.close(); process.exit(ok ? 0 : 1)
