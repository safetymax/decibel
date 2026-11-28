// Keyboard only: Tab through the chat view (every stop has a visible focus mark and a name), Ctrl+K
// switches channels, Escape closes dialogs. Run via: tools/e2e/voice.sh <out> tools/e2e/keyboard.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
setTimeout(() => { console.error('WATCHDOG: keyboard.mjs took over 90 s', JSON.stringify(checks)); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const p = await (await b.newContext({ viewport: { width: 1300, height: 850 } })).newPage()
const errs = []
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
await p.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id) })
await p.waitForTimeout(500)
await p.mouse.click(700, 300) // focus the page, nothing in particular
const stops = []
for (let i = 0; i < 60; i++) {
  await p.keyboard.press('Tab')
  stops.push(await p.evaluate(() => {
    const el = document.activeElement
    if (!el || el === document.body) return null
    const ring = (e) => { const cs = getComputedStyle(e); return (cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0) || (cs.boxShadow && cs.boxShadow !== 'none') }
    // a ring on the element or on its box (text fields drawn inside a framed box)
    const visible = ring(el) || (el.parentElement && ring(el.parentElement))
    const name = el.getAttribute('aria-label') || el.getAttribute('title') || (el.textContent ?? '').trim().slice(0, 40) || el.getAttribute('placeholder') || ''
    return { tag: el.tagName.toLowerCase(), name, visible, cls: String(el.className).slice(0, 40) }
  }))
}
const real = stops.filter(Boolean)
const noRing = real.filter((s) => !s.visible)
const noName = real.filter((s) => !s.name)
checks.manyStops = new Set(real.map((s) => s.tag + s.name)).size > 15
checks.ringsVisible = noRing.length === 0
checks.namesPresent = noName.length === 0
if (noRing.length) console.error('no focus ring:', JSON.stringify(noRing.slice(0, 8)))
if (noName.length) console.error('no name:', JSON.stringify(noName.slice(0, 8)))
// Ctrl+K: switch to #random by keyboard
await p.keyboard.press('Control+k')
await p.keyboard.type('random')
await p.keyboard.press('Enter')
checks.ctrlK = await p.waitForFunction(() => { const s = window.decibel.app.active; return s.channels.find((c) => c.id === window.decibel.app.activeChannel[s.hostPort])?.name === 'random' }, null, { timeout: 3000 }).then(() => true, () => false)
// Escape closes the join dialog
await p.evaluate(() => { window.decibel.app.joinOpen = true })
await p.waitForTimeout(200)
await p.keyboard.press('Escape')
checks.escapeCloses = await p.evaluate(() => !window.decibel.app.joinOpen)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
