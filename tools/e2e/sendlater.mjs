// Send later: type, clock button, "In 1 hour"; the box clears, the "waiting" line lists it with its
// time, Cancel removes it on the server too. (Sending at the time: Go TestScheduledMessages.)
// Run via: tools/e2e/voice.sh <out> tools/e2e/sendlater.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: sendlater.mjs took over 60 s'); process.exit(1) }, 60000).unref()
const b = await chromium.launch(); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
await p.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id) })
const checks = {}
const box = p.getByPlaceholder(/Message #/)
checks.noClockWhenEmpty = (await p.getByTitle('Send later').count()) === 0
await box.fill('Game night starts now!')
await p.getByTitle('Send later').click()
await p.getByRole('dialog', { name: 'Send later' }).screenshot({ path: out + '/sendlater-pop.png' })
await p.getByRole('button', { name: 'In 1 hour' }).click()
await p.getByText('1 message waiting to be sent').waitFor({ timeout: 5000 })
checks.cleared = (await box.inputValue()) === ''
checks.listed = await p.locator('.waiting li').filter({ hasText: 'Game night starts now!' }).count() === 1
checks.onServer = await p.evaluate(async () => (await window.decibel.app.active.conn.request('scheduled.list')).scheduled.length === 1)
await p.locator('.composer').screenshot({ path: out + '/sendlater-waiting.png' })
await p.locator('.waiting li').getByRole('button', { name: 'Cancel' }).click()
await p.waitForTimeout(400)
checks.cancelled = (await p.locator('.waiting').count()) === 0 && await p.evaluate(async () => (await window.decibel.app.active.conn.request('scheduled.list')).scheduled.length === 0)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
