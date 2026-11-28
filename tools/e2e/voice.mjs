// Headless voice check: two browser clients with fake microphones join the same voice channel
// on a --dev server and must hear each other. No GUI (headless Chromium only).
// Usage: node tools/e2e/voice.mjs <claim-link> [client-url] [outdir]
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 }, permissions: ['microphone'] })
  const p = await ctx.newPage()
  p.on('console', (m) => m.type() === 'error' && errs.push(name + ': ' + m.text()))
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
for (const p of [a, c]) {
  // Chromium's fake microphone is almost silent; use Decibel's debug test tone instead.
  await p.evaluate(() => { window.decibelVoice.settings.testTone = true })
  await p.getByRole('button', { name: /Lounge/ }).first().click()
}
await a.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
await c.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
await a.waitForTimeout(6000)
const sa = await a.evaluate(() => JSON.parse(JSON.stringify(window.decibelVoice.debug())))
const sc = await c.evaluate(() => JSON.parse(JSON.stringify(window.decibelVoice.debug())))
const parts = await a.evaluate(() => { const s = window.decibel.app.active; return JSON.parse(JSON.stringify(s.voice)) })
await a.screenshot({ path: out + '/voice-a.png' })
// Mute Bob: his outgoing audio stops.
await c.getByRole('button', { name: 'Mute' }).first().click()
await c.waitForTimeout(3000)
const muted = await c.evaluate(() => JSON.parse(JSON.stringify(window.decibelVoice.debug())))
await c.screenshot({ path: out + '/voice-b-muted.png' })
await a.getByRole('button', { name: 'Leave voice' }).click()
await a.waitForTimeout(800)
const left = await c.evaluate(() => JSON.parse(JSON.stringify(window.decibel.app.active.voice)))
console.log(JSON.stringify({ alice: sa, bob: sc, participants: parts, bobMuted: muted, afterAliceLeft: left, errors: errs }, null, 1))
const ok = sa.stats.recvKbps > 5 && sc.stats.recvKbps > 5 && muted.stats.sendKbps < sc.stats.sendKbps
console.log(ok ? 'VOICE OK' : 'VOICE FAILED')
await b.close()
process.exit(ok ? 0 : 1)
