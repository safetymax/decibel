// Moth avatar decoration: renders on the picture's corner in chat and the member list at different sizes.
// (Signing/validation: vitest profile-sign + Go profile tests.) Run via: tools/e2e/voice.sh <out> tools/e2e/mothdeco.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: mothdeco.mjs took over 60 s'); process.exit(1) }, 60000).unref()
const b = await chromium.launch(); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
await p.evaluate(() => {
  const s = window.decibel.app.active
  window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id)
  const ms = ['rosie', 'luna', 'dusk']; let i = 0
  for (const t of Object.keys(s.profiles)) { const pr = s.profiles[t]; if (pr && pr.name !== 'Alice') s.profiles[t] = { ...pr, decoration: { ...(i === 1 ? { style: 'ring', colors: ['#9db7d5'] } : {}), moth: ms[i++ % 3] } } }
})
await p.waitForTimeout(500)
const n = await p.locator('.deco-moth').count()
await p.screenshot({ path: out + '/mothdeco.png' })
const ok = n > 3 && !errs.length
console.log(JSON.stringify({ ok, mothsShown: n, errs }))
await b.close(); process.exit(ok ? 0 : 1)
