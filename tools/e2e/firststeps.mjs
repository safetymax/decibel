// First steps on Home: shown for a new account, ticks off "Join a voice channel" after a voice join, can be hidden.
// Run via tools/e2e/voice.sh <out> tools/e2e/firststeps.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
await a.getByRole('button', { name: 'Home' }).click()
const shown = await a.getByRole('region', { name: 'First steps' }).isVisible()
const before = await a.getByRole('region', { name: 'First steps' }).locator('li.done').count()
await a.screenshot({ path: out + '/firststeps.png' })
await a.evaluate(() => window.decibel.app.set('triedVoice', true))
await a.waitForTimeout(200)
const after = await a.getByRole('region', { name: 'First steps' }).locator('li.done').count()
await a.getByRole('button', { name: 'Hide first steps' }).click()
const hidden = (await a.getByRole('region', { name: 'First steps' }).count()) === 0
const ok = shown && after === before + 1 && hidden && !errs.length
console.log(JSON.stringify({ ok, shown, before, after, hidden, errs }))
await b.close()
process.exit(ok ? 0 : 1)
