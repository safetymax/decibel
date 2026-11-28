// UX review fixes (docs/ux/2026-11-27-review.html): typing anywhere writes into the message box
// (not while a dialog is open), voice room tiles take a color, avatars with pictures sit on a neutral tile.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/uxfixes.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: uxfixes.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] })
const errs = [], checks = {}
async function client(name, invite, w = 1400) {
  const p = await (await b.newContext({ viewport: { width: w, height: 860 }, permissions: ['microphone'] })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
await a.getByRole('button', { name: 'general' }).first().click()
// type anywhere
await a.locator('main, .chat').first().click({ position: { x: 300, y: 300 } }).catch(() => {})
await a.evaluate(() => document.activeElement?.blur())
await a.keyboard.type('hello there')
const box = a.getByPlaceholder(/Message #/)
checks.typeAnywhere = (await box.inputValue()) === 'hello there' && await box.evaluate((el) => el === document.activeElement)
await box.fill('')
// not while a dialog is open
await a.evaluate(() => document.activeElement?.blur())
await a.locator('[aria-label="Members"]').getByText('Alice', { exact: true }).first().click()
await a.getByRole('dialog', { name: 'Profile' }).waitFor()
await a.keyboard.type('x')
checks.notInDialogs = (await box.inputValue()) === ''
await a.keyboard.press('Escape')
// B8: narrow window hides the member list; its button brings it back; one-line header
const members = a.locator('[aria-label="Members"]')
await a.setViewportSize({ width: 900, height: 700 })
await members.waitFor({ state: 'detached', timeout: 3000 }).catch(() => {})
checks.narrowHidesMembers = (await members.count()) === 0
await a.getByTestId('members-toggle').click()
checks.narrowToggleShows = await members.isVisible().catch(() => false)
checks.headerOneLine = await a.locator('header.top h1').evaluate((el) => el.getBoundingClientRect().height < 30)
await a.getByTestId('members-toggle').click()
checks.narrowToggleHides = (await members.count()) === 0
await a.setViewportSize({ width: 1280, height: 860 })
await members.waitFor({ timeout: 3000 }).catch(() => {})
checks.wideShowsMembers = await members.isVisible().catch(() => false)
// H5/P5/P6: the app's server Overview: hosting line + admin panel button (owner), grouped fingerprint, reach in a sentence
await a.evaluate(() => { window.decibel.app.view = 'admin' })
await a.getByTestId('hosting-line').waitFor({ timeout: 5000 })
checks.hostingLine = (await a.getByTestId('open-admin-panel').count()) === 1
checks.fpGrouped = (await a.getByTestId('server-fp').locator('span').count()) === 8
checks.reachSentence = await a.getByTestId('reach').innerText({ timeout: 15000 }).then((t) => /friends/.test(t) && !/port_mapping|\[network\]/.test(t), () => false)
await a.evaluate(() => { window.decibel.app.view = 'chat' })
// voice room tile color
await a.getByRole('button', { name: /Lounge/ }).first().click()
const tile = a.getByTestId('voice-tile').first()
await tile.waitFor({ timeout: 10000 })
checks.tileColored = await tile.evaluate((el) => getComputedStyle(el).getPropertyValue('--tile').trim().startsWith('#'))
checks.tileNotHuge = await tile.evaluate((el) => el.getBoundingClientRect().height <= 300)
await a.screenshot({ path: out + '/uxfixes-voice.png' })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
