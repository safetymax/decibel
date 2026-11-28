// Opening a chat lands at the newest message, also with unread messages and content that grows later
// (pictures/previews loading). Run via tools/e2e/voice.sh <out> tools/e2e/scroll.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
await a.getByRole('button', { name: 'general' }).click()
await a.waitForTimeout(800)
await a.getByRole('button', { name: 'random' }).click()
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
await c.evaluate(async () => { const s = window.decibel.app.active; const g = s.channels.find((x) => x.name === 'general').id; for (let i = 0; i < 45; i++) { for (;;) { try { await s.send(g, `message ${i}\n` + 'line\n'.repeat(i % 4)); break } catch (e) { await new Promise((r) => setTimeout(r, e?.retry_ms ?? 700)) } } } })
await a.waitForTimeout(1200)
// Reload so history comes from the server with 70 unread messages.
await a.reload()
await a.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await a.getByRole('button', { name: 'general' }).click()
await a.waitForTimeout(1200)
const gap = () => a.evaluate(() => { const s = document.querySelector('.scroll'); return Math.round(s.scrollHeight - s.scrollTop - s.clientHeight) })
const atOpen = await gap()
// Content grows after opening (a picture loading): still pinned.
await a.evaluate(() => { const d = document.createElement('div'); d.style.height = '400px'; document.querySelector('.scroll .group:last-child')?.appendChild(d) })
await a.waitForTimeout(300)
const afterGrow = await gap()
// Content grows ABOVE the view (an older picture loading); with browser scroll anchoring this used to unstick.
await a.evaluate(() => { const d = document.createElement('div'); d.style.height = '500px'; document.querySelectorAll('.scroll .group')[3]?.appendChild(d) })
await a.waitForTimeout(300)
const afterGrowAbove = await gap()
// The visible area shrinks (reply bar, typing line, taller composer): still pinned.
await a.evaluate(() => { const d = document.createElement('div'); d.id = 'shrink'; d.style.height = '140px'; d.style.flex = 'none'; document.querySelector('.scroll').after(d) })
await a.waitForTimeout(300)
const afterShrink = await gap()
await a.screenshot({ path: out + '/scroll.png' })
const ok = atOpen < 4 && afterGrow < 4 && afterGrowAbove < 4 && afterShrink < 4 && !errs.length
console.log(JSON.stringify({ ok, atOpen, afterGrow, afterGrowAbove, afterShrink, errs }))
await b.close()
process.exit(ok ? 0 : 1)
