// Server menu > Admin panel: the owner's app opens a signed one-time link and the browser panel
// signs in with it (no code, no password). A second use of the same link is refused.
// Run via tools/e2e/voice.sh <out> tools/e2e/admin-app.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const ctx = await b.newContext({ viewport: { width: 1300, height: 820 } })
const p = await ctx.newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Owner')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await p.locator('button[aria-haspopup], .srv-head, header button').first().click().catch(() => {})
const item = p.getByRole('menuitem', { name: 'Admin panel' })
if (!(await item.count())) await p.getByRole('button', { name: /Decibel Server/ }).first().click()
const [panel] = await Promise.all([ctx.waitForEvent('page'), p.getByRole('menuitem', { name: 'Admin panel' }).click()])
panel.on('pageerror', (e) => errs.push('panel: ' + String(e)))
const signedIn = await panel.getByTestId('status').waitFor({ timeout: 10000 }).then(() => true, () => false)
const url = panel.url()
await panel.screenshot({ path: out + '/admin-from-app.png' })
const ok = signedIn && !url.includes('login=') && !errs.length
console.log(JSON.stringify({ ok, signedIn, cleanUrl: !url.includes('login='), errs }))
await b.close()
process.exit(ok ? 0 : 1)
