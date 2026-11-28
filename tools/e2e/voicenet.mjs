// Connection quality: Bob reports a weak connection, Alice sees the signal mark next to his name;
// the voice bar shows the ping with its '?' explainer. Run via tools/e2e/voice.sh <out> tools/e2e/voicenet.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
const watchdog = setTimeout(() => { console.log(JSON.stringify({ ok: false, errs: ['watchdog'] })); process.exit(1) }, 90000)
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 }, permissions: ['microphone'] })
  const p = await ctx.newPage()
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
  await p.evaluate(() => { window.decibelVoice.settings.testTone = true })
  await p.getByRole('button', { name: /Lounge/ }).first().click()
}
await a.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
await c.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
// The real reporter only sends after 4 s of a weak connection; a loopback is never weak, so send directly.
await c.evaluate(() => window.decibel.app.active.conn.request('voice.net', { net: 'weak' }))
await a.locator('.net.weak').first().waitFor({ timeout: 8000 })
const title = await a.locator('.net.weak').first().getAttribute('title')
// Ping + explainer in the voice bar (stats arrive every 2 s).
await a.locator('.bar .ping').waitFor({ timeout: 8000 })
const explain = await a.locator('.bar button[aria-label*="voice connection" i], .bar .explain').count()
await a.screenshot({ path: out + '/voicenet.png' })
await c.evaluate(() => window.decibel.app.active.conn.request('voice.net', { net: 'good' }))
await a.waitForFunction(() => !document.querySelector('.net.weak'), null, { timeout: 8000 })
const ok = /Weak connection/.test(title ?? '') && explain > 0 && !errs.length
console.log(JSON.stringify({ ok, title, explain, errs }))
clearTimeout(watchdog); await b.close(); process.exit(ok ? 0 : 1)
