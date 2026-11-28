// Co-owners + owner notices: Alice (owner) makes Bob a co-owner from his member card; Bob's app knows
// at once (he can now make co-owners too). A notice the server raises (debug: dev.notice) shows for
// both owners in the channel list, not for Carol; Hide hides it. Run via: tools/e2e/voice.sh <out> tools/e2e/owners.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
setTimeout(() => { console.error('WATCHDOG: owners.mjs took over 90 s', JSON.stringify(checks)); process.exit(1) }, 90000).unref()
const b = await chromium.launch(); const errs = []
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
await a.waitForFunction(() => Object.values(window.decibel.app.active.members).some((m) => window.decibel.app.active.displayName(m.token) === 'Bob'), null, { timeout: 5000 })
await a.locator('.members, [aria-label="Members"]').getByText('Bob', { exact: true }).first().click()
a.once('dialog', (d) => d.accept())
await a.getByTestId('co-owner').click()
await a.mouse.click(700, 400)
checks.bobKnows = await bob.waitForFunction(() => window.decibel.app.active.you.owner === true, null, { timeout: 5000 }).then(() => true, () => false)
// a notice from the server (dev-only debug call) reaches both owners, not Carol
await a.evaluate(() => window.decibel.app.active.conn.request('dev.notice', { id: 'disk', level: 'warn', text: 'The disk is almost full: 1.2 GB left.', where: 'storage' }))
checks.aliceSees = await a.getByTestId('owner-notice').filter({ hasText: '1.2 GB left' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
checks.bobSees = await bob.getByTestId('owner-notice').waitFor({ timeout: 5000 }).then(() => true, () => false)
await carol.waitForTimeout(500)
checks.carolNot = (await carol.getByTestId('owner-notice').count()) === 0
await a.locator('aside').first().screenshot({ path: out + '/owner-notice.png' }).catch(() => {})
await a.getByTestId('owner-notice').getByRole('button', { name: 'Hide' }).click({ timeout: 5000 })
checks.hidden = (await a.getByTestId('owner-notice').count()) === 0
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
