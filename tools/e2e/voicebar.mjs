// Voice bar layout: the connection status never overlaps the buttons (Max 2026-11-27: icons sat on top
// of the status). Joins voice, enables every tool button that a browser can show, checks bounding boxes.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/voicebar.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: voicebar.mjs took over 60 s'); process.exit(1) }, 60000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] })
const ctx = await b.newContext({ viewport: { width: 1000, height: 700 }, permissions: ['microphone'] })
const p = await ctx.newPage()
const errs = []
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Max')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await p.evaluate(() => { window.decibelVoice.settings.inputMode = 'ptt' })
await p.getByRole('button', { name: /Lounge/ }).first().click()
await p.locator('.bar[role="status"]').waitFor({ timeout: 10000 })
await p.waitForTimeout(2500) // ping shows up
const boxes = await p.evaluate(() => {
  const r = (el) => { const b = el.getBoundingClientRect(); return { x: b.x, y: b.y, w: b.width, h: b.height } }
  const st = document.querySelector('.bar[role="status"] .st')
  const btns = [...document.querySelectorAll('.bar[role="status"] button, .tools button, .tools .ptt')].filter((e) => e.offsetParent && !st.contains(e))
  return { st: r(st), btns: btns.map(r), text: st.textContent }
})
const hit = (a, c) => a.x < c.x + c.w && c.x < a.x + a.w && a.y < c.y + c.h && c.y < a.y + a.h
const overlaps = boxes.btns.filter((x) => hit(boxes.st, x)).length
await p.locator('.bar[role="status"]').screenshot({ path: out + '/voicebar.png' }).catch(() => {})
await p.screenshot({ path: out + '/voicebar-full.png', clip: { x: 0, y: 500, width: 400, height: 200 } })
const ok = overlaps === 0 && boxes.btns.length >= 3 && !errs.length
console.log(JSON.stringify({ ok, overlaps, buttons: boxes.btns.length, status: boxes.text, errs }))
await b.close()
process.exit(ok ? 0 : 1)
