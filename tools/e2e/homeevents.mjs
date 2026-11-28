// Home "Coming up": an event planned on a server shows on Home with time + RSVP; going toggles.
// Run via tools/e2e/voice.sh <out> tools/e2e/homeevents.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const watchdog = setTimeout(() => { console.log(JSON.stringify({ ok: false, errs: ['watchdog'] })); process.exit(1) }, 60000)
const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await p.evaluate(async () => {
  const s = window.decibel.app.active
  await s.conn.request('event.create', { title: 'Valheim night', description: '', starts_at: Date.now() + 2 * 3600_000, ends_at: 0, channel_id: null })
  await s.conn.request('event.create', { title: 'Far away', description: '', starts_at: Date.now() + 20 * 24 * 3600_000, ends_at: 0, channel_id: null })
})
await p.getByRole('button', { name: 'Home' }).click()
await p.locator('.erow').first().waitFor({ timeout: 8000 })
const rows = await p.$$eval('.erow .ebody b', (e) => e.map((x) => x.textContent))
const rel = await p.locator('.erow .ewhen small').first().textContent()
const goingBefore = await p.evaluate(() => window.decibel.app.active.events.find((e) => e.title === 'Valheim night').going.length)
const labelBefore = await p.locator('.erow button').first().textContent()
await p.locator('.erow button').first().click()
await p.waitForFunction((n) => window.decibel.app.active.events.find((e) => e.title === 'Valheim night').going.length !== n, goingBefore, { timeout: 8000 })
await p.waitForTimeout(200)
const label = await p.locator('.erow button').first().textContent()
await p.screenshot({ path: out + '/home-events.png' })
const ok = rows.length === 1 && rows[0] === 'Valheim night' && rel === 'in 2 h' && labelBefore === (goingBefore ? 'Not going' : "I'm going") && label === (goingBefore ? "I'm going" : 'Not going') && !errs.length
console.log(JSON.stringify({ ok, rows, rel, goingBefore, labelBefore, label, errs }))
clearTimeout(watchdog); await b.close(); process.exit(ok ? 0 : 1)
