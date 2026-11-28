// Sound styles: Settings > Notifications > Sound style. Picking one saves it, plays it once (counts
// the synthesized notes), and later cues use it. Screenshot of the section.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/soundset.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: soundset.mjs took over 60 s'); process.exit(1) }, 60000).unref()
const b = await chromium.launch()
const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 900 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
// Count oscillators and their frequencies (no real audio needed).
await p.addInitScript(() => {
  window.__osc = []
  const orig = AudioContext.prototype.createOscillator
  AudioContext.prototype.createOscillator = function () { const o = orig.call(this); const s = o.start.bind(o); o.start = (t) => { window.__osc.push({ f: o.frequency.value, type: o.type }); s(t) }; return o }
})
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
await p.evaluate(() => window.decibel.app.openSettings('notifications'))
const group = p.getByRole('radiogroup', { name: 'Sound style' })
await group.waitFor({ timeout: 5000 })
const checks = {}
checks.defaultSoft = await group.getByRole('radio', { name: /Soft/ }).getAttribute('aria-checked') === 'true'
await p.evaluate(() => { window.__osc = [] })
await group.getByRole('radio', { name: /Wood/ }).click()
await p.waitForTimeout(300)
const osc = await p.evaluate(() => window.__osc)
checks.saved = await p.evaluate(() => window.decibel.app.settings.soundSet) === 'wood'
checks.played = osc.length === 4 // two notes x (note + overtone)
await p.screenshot({ path: out + '/soundset.png' })
await group.getByRole('radio', { name: /Warm/ }).click()
await p.waitForTimeout(200)
await p.evaluate(() => { window.__osc = [] })
// A later cue (as if a notification came) uses the chosen style: triangle waves.
await p.evaluate(() => window.decibel.debug.cue('notify'))
await p.waitForTimeout(200)
const later = await p.evaluate(() => window.__osc)
checks.laterCueUsesStyle = later.length > 0 && later.every((o) => o.type === 'triangle')
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, osc, errs }))
await b.close()
process.exit(ok ? 0 : 1)
