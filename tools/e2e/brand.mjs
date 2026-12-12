// Design update (Max's picks 2026-11-26): theme packs render (screenshots), the speaking-style setting
// switches between waveform ring and steady ring, and Voice settings shows the dB meter (B2) with the
// draggable "opens here" line. Run via: tools/e2e/voice.sh <outdir> tools/e2e/brand.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: brand.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] })
const errs = []
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 800 }, permissions: ['microphone'] })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
  return p
}
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const bob = await client('Bob', inv)
await bob.evaluate(() => { window.decibelVoice.settings.testTone = true })
await bob.getByRole('button', { name: /Lounge/ }).first().click()
const checks = {}
const lines = () => a.evaluate(() => document.querySelectorAll('svg.bars line').length)
checks.waveDefault = await a.waitForFunction(() => document.querySelectorAll('svg.bars line').length > 3, null, { timeout: 8000 }).then(() => true, () => false)
await a.evaluate(() => window.decibel.app.set('speakingStyle', 'ring'))
await a.waitForTimeout(300)
checks.ringWhenChosen = (await lines()) === 0 && (await a.locator('.sr.ring.on').count()) > 0
await a.evaluate(() => { window.decibel.app.set('speakingStyle', 'wave'); window.decibel.app.set('reduceMotion', true) })
await a.waitForTimeout(300)
checks.ringWhenReducedMotion = (await lines()) === 0
await a.evaluate(() => window.decibel.app.set('reduceMotion', false))
// Theme packs.
const names = await a.evaluate(async () => (await import('/src/lib/theme.ts')).BUILTIN_THEMES.map((t) => t.name))
checks.themes = names.join(',') === 'Dusk,Dawn,Night,Studio,Forest,High contrast'
for (const n of names.slice(2)) {
  await a.evaluate(async (n) => { const { BUILTIN_THEMES } = await import('/src/lib/theme.ts'); window.decibel.app.setTheme(BUILTIN_THEMES.find((t) => t.name === n)) }, n)
  await a.waitForTimeout(250)
  await a.screenshot({ path: `${out}/theme-${n.replace(' ', '-').toLowerCase()}.png` })
}
// Voice settings: dB meter with the threshold slider over it (voice activity mode).
await a.evaluate(() => window.decibel.app.openSettings('voice'))
await a.getByRole('meter', { name: 'Microphone level' }).waitFor({ state: 'attached', timeout: 5000 })
const slider = a.getByRole('slider', { name: /Your mic opens at this level/ })
checks.meter = (await slider.count()) === 1
if (checks.meter) {
  await slider.focus()
  const before = await slider.inputValue()
  await slider.press('ArrowRight')
  checks.thresholdMoves = Number(await slider.inputValue()) === Number(before) + 1
}
await a.screenshot({ path: out + '/voice-meter.png' })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
