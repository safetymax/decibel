// Friends page: friend link + QR code, "where friends can reach you". Run via tools/e2e/voice.sh <out> tools/e2e/friends-page.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 900 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Owner')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.dm?.ready && window.decibel.app.dm.routes.length > 0, null, { timeout: 30000 })
await p.getByRole('button', { name: 'Home' }).click()
await p.locator('nav button.nv', { hasText: /Friends/ }).first().click()
await p.getByRole('button', { name: 'Make my friend link' }).click()
await p.getByRole('button', { name: 'QR code' }).click()
await p.waitForTimeout(400)
const qr = await p.locator('svg.qr').count()
const reach = await p.locator('.reach li').allTextContents()
await p.screenshot({ path: out + '/friends-page.png', fullPage: true })
const ok = qr === 1 && reach.some((t) => t.includes('Friends can reach you')) && !errs.length
console.log(JSON.stringify({ ok, qr, reach, errs }))
await b.close()
process.exit(ok ? 0 : 1)
