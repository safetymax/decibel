// One profile, everywhere: Alice is on two servers, edits her profile once in the Studio, and both
// servers show it; then she changes her name only on the second server.
// Run via tools/e2e/friendlink.sh <out> tools/e2e/profile-two.mjs
import { chromium } from 'playwright'
const [linkA, linkB, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(linkA))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.servers?.length === 1 && window.decibel.app.active?.status === 'ready', null, { timeout: 30000 })
await p.evaluate((l) => { window.decibel.app.pendingInvite = window.decibel.parseInvite ? window.decibel.parseInvite(l) : null }, linkB)
if (!(await p.evaluate(() => !!window.decibel.app.pendingInvite))) { await p.goto(base + '/?invite=' + encodeURIComponent(linkB)) }
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel.app.servers.length === 2 && window.decibel.app.servers.every((s) => s.status === 'ready'), null, { timeout: 30000 })
const res = {}
const names = () => p.evaluate(() => window.decibel.app.servers.map((s) => [s.profiles[s.token]?.name, s.profiles[s.token]?.pronouns ?? '']))
await p.keyboard.press('Control+Comma')
await p.getByRole('button', { name: 'Profile', exact: true }).click()
await p.getByLabel(/^Display name/).fill('Alice Everywhere')
await p.getByPlaceholder('e.g. she/her').fill('she/her')
await p.getByRole('button', { name: 'Save profile' }).click()
await p.waitForTimeout(1500)
res.both = await names()
await p.locator('.scope select').selectOption({ index: 2 })
await p.getByLabel(/^Display name/).fill('Ali on B')
await p.getByRole('button', { name: 'Save profile' }).click()
await p.waitForTimeout(1500)
res.split = await names()
const ok = res.both.every(([n, pr]) => n === 'Alice Everywhere' && pr === 'she/her') && res.split[0][0] === 'Alice Everywhere' && res.split[1][0] === 'Ali on B' && res.split[1][1] === 'she/her' && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
