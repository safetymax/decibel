// Moth moments in the app (Max's picks 2026-11-26): a server that can't be reached shows the moth asleep
// by a dark lamp with "Try now"; a crash in a view shows the moth with a bandage and "Try again" recovers;
// What's new shows the moth. Run via: tools/e2e/voice.sh <outdir> tools/e2e/mothscreens.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: mothscreens.mjs took over 60 s'); process.exit(1) }, 60000).unref()
const b = await chromium.launch()
const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
const checks = {}
// 1) Can't reach (simulated: nothing loaded, connection failed).
await p.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.view = 'chat'; s.channels = []; s.status = 'error' })
checks.asleep = await p.getByRole('heading', { name: /is asleep/ }).waitFor({ timeout: 5000 }).then(() => true, () => false)
checks.asleepMoth = (await p.locator('.asleep svg[aria-label$="the moth"]').count()) === 1 && (await p.locator('.asleep .lamp').count()) === 1
await p.screenshot({ path: out + '/moth-asleep.png' })
await p.evaluate(() => { window.decibel.app.active.status = 'connecting' })
checks.connecting = await p.getByRole('heading', { name: /Reaching/ }).waitFor({ timeout: 3000 }).then(() => true, () => false)
// 2) A crash in the view: moth with a bandage, Try again brings the view back.
await p.evaluate(() => { window.decibel.app.view = 'home' })
await p.waitForTimeout(200)
await p.evaluate(() => window.decibel.debug.crash())
checks.broken = await p.getByRole('heading', { name: 'Something broke here' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
await p.screenshot({ path: out + '/moth-broken.png' })
errs.splice(0) // the test crash itself is expected
await p.getByRole('button', { name: 'Try again' }).click()
checks.recovered = await p.getByRole('heading', { name: /Good (morning|afternoon|evening)|Still up/ }).waitFor({ timeout: 5000 }).then(() => true, () => false)
// 3) What's new with the moth.
await p.evaluate(async () => { const { CHANGELOG } = await import('/src/lib/changelog.ts'); window.decibel.app.whatsNew = CHANGELOG.find((r) => r.title === 'The Look Update') })
checks.whatsNewMoth = await p.getByRole('dialog', { name: "What's new" }).locator('svg[aria-label$="the moth"]').waitFor({ timeout: 3000 }).then(() => true, () => false)
await p.screenshot({ path: out + '/moth-whatsnew.png' })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
