// Shared ban lists (client side): Alice bans Bob from his member card with "Share this ban"; the
// server's signed /api/banlist then names Bob with the reason. A plain ban isn't shared.
// Run via: tools/e2e/voice.sh <out> tools/e2e/banshare.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
setTimeout(() => { console.error('WATCHDOG: banshare.mjs took over 90 s', JSON.stringify(checks)); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
  return p
}
const a = await client('Alice', link)
const inv = () => a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const bob = await client('Bob', await inv())
const carol = await client('Carol', await inv())
const tok = (p) => p.evaluate(() => window.decibel.app.active.token)
const [bobTok, carolTok] = [await tok(bob), await tok(carol)]
const openCard = async (name) => {
  await a.waitForFunction((n) => Object.values(window.decibel.app.active.members).some((m) => window.decibel.app.active.displayName(m.token) === n), name, { timeout: 5000 })
  await a.locator('.members, [aria-label="Members"]').getByText(name, { exact: true }).first().click()
}
// Bob: banned and shared
await openCard('Bob')
await a.getByRole('button', { name: 'Ban', exact: true }).click()
const form = a.getByTestId('ban-form')
checks.formShown = await form.isVisible()
await form.getByLabel('Reason', { exact: true }).fill('posting scam links')
await form.getByText('Share this ban').click()
await a.locator('.card.menu-pop').screenshot({ path: out + '/banshare-form.png' }).catch(() => {})
await form.getByTestId('ban-go').click()
await a.getByText('Banned and shared').waitFor({ timeout: 5000 }).catch(() => {})
await a.keyboard.press('Escape')
// Carol: banned, not shared
await a.evaluate((t) => window.decibel.app.active.conn.request('mod.ban', { token: t, reason: 'private' }), carolTok)
const list = await (await fetch('http://127.0.0.1:7711/api/banlist')).json()
checks.sharedListed = list.entries.length === 1 && list.entries[0].token === bobTok && list.entries[0].reason === 'posting scam links' && !!list.sig
checks.plainNotShared = !list.entries.some((e) => e.token === carolTok)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
