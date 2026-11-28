// Reports to moderators: Bob writes something rude, Cara reports it from the message toolbar, Alice
// (owner = moderator) sees the live count, opens Server settings > Reports and removes the message.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/reports.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: reports.mjs took over 90 s'); process.exit(1) }, 90000).unref()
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
const inv = (p) => p.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const a = await client('Alice', link)
const bob = await client('Bob', await inv(a))
const cara = await client('Cara', await inv(a))
const general = (p) => p.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id) })
await general(bob); await general(cara)
await bob.evaluate(async () => { const s = window.decibel.app.active; await s.send(s.channels.find((c) => c.name === 'general').id, 'you all are terrible at this game') })
const msg = cara.locator('main').getByText('you all are terrible at this game')
await msg.waitFor({ timeout: 8000 })
await msg.hover()
const checks = {}
checks.noFlagOnOwn = await bob.locator('main').getByText('you all are terrible at this game').hover().then(() => bob.getByRole('button', { name: 'Report to moderators' }).count()) === 0
await cara.getByRole('button', { name: 'Report to moderators' }).last().click()
const dlg = cara.getByRole('dialog', { name: 'Report message' })
await dlg.getByText('Harassment').click()
await dlg.locator('textarea').fill('third time today')
await cara.screenshot({ path: out + '/report-dialog.png' })
await dlg.getByRole('button', { name: 'Send report' }).click()
checks.thanks = await dlg.getByText('Thanks, the moderators will look at it').waitFor({ timeout: 5000 }).then(() => true, () => false)
await dlg.getByRole('button', { name: 'Close' }).click()
checks.liveCount = await a.waitForFunction(() => window.decibel.app.active.reportsOpen === 1, null, { timeout: 5000 }).then(() => true, () => false)
checks.notModCount = await cara.evaluate(() => window.decibel.app.active.reportsOpen) === 0
await a.evaluate(() => { window.decibel.app.view = 'admin' })
await a.getByRole('button', { name: /^Reports/ }).click()
await a.getByText('third time today').waitFor({ timeout: 5000 }).catch(() => errs.push('report not listed'))
checks.listed = await a.getByText('Harassment', { exact: true }).count() === 1
await a.screenshot({ path: out + '/reports-admin.png' })
a.once('dialog', (d) => d.accept())
await a.getByRole('button', { name: 'Remove message' }).click()
checks.cleared = await a.waitForFunction(() => window.decibel.app.active.reportsOpen === 0, null, { timeout: 5000 }).then(() => true, () => false)
checks.messageGone = await cara.locator('main').getByText('you all are terrible at this game').waitFor({ state: 'detached', timeout: 5000 }).then(() => true, () => false)
await a.getByRole('radio', { name: 'Handled' }).click()
checks.handled = await a.getByText(/Message removed/).waitFor({ timeout: 5000 }).then(() => true, () => false)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
