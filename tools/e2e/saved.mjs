// Saved messages: bookmark a message from its toolbar, find it in Home > Saved, open it from there,
// remove it again. Run via: tools/e2e/voice.sh <out> tools/e2e/saved.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: saved.mjs took over 60 s'); process.exit(1) }, 60000).unref()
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
await box.fill('The world seed is 8675309'); await box.press('Enter')
const msg = p.locator('.msg', { hasText: 'The world seed is 8675309' }).last()
await msg.hover()
await msg.getByTitle('Save message').click()
await msg.hover()
checks.toggled = (await msg.getByTitle('Remove from saved').count()) === 1
await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'saved' } })
const row = p.getByTestId('saved-inbox').locator('li', { hasText: 'The world seed is 8675309' })
checks.listed = await row.waitFor({ timeout: 5000 }).then(() => true, () => false)
await p.locator('main.pane').screenshot({ path: out + '/saved.png' })
await row.getByTitle('Remove from saved').click()
await p.waitForTimeout(300)
checks.removed = (await row.count()) === 0 && await p.evaluate(async () => (await window.decibel.app.active.conn.request('saved.list')).messages.length === 0)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
