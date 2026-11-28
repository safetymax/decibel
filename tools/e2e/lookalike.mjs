// Pretending to be someone: Sarah and Alice are friends; "S4rah" (another account) joins. Alice opens
// S4rah's card: "Not your friend Sarah". "Sarah" herself shows no warning. Two Bobs get the same-name hint.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/lookalike.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: lookalike.mjs took over 120 s'); process.exit(1) }, 120000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1400, height: 860 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const inv = (p) => p.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const a = await client('Alice', link)
const sarah = await client('Sarah', await inv(a))
const dmReady = (p) => p.waitForFunction(() => window.decibel.app.dm?.ready && window.decibel.app.dm.routes.length > 0, null, { timeout: 20000 })
await dmReady(a); await dmReady(sarah)
const tA = await a.evaluate(() => window.decibel.app.dm.token)
const tS = await sarah.evaluate(() => window.decibel.app.dm.token)
await sarah.evaluate((t) => window.decibel.app.dm.sendRequest(window.decibel.app.active, t), tA)
await a.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'incoming', tS, { timeout: 20000 })
await a.evaluate((t) => window.decibel.app.dm.accept(t), tS)
await a.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'friend', tS, { timeout: 20000 })
await client('S4rah', await inv(a))
await client('Bob', await inv(a))
await client('B0b', await inv(a))
await a.waitForFunction(() => Object.keys(window.decibel.app.active.members).length >= 5, null, { timeout: 10000 })
const list = a.locator('[aria-label="Members"]')
const card = async (name) => {
  await list.getByText(name, { exact: true }).first().click()
  const c = a.getByRole('dialog', { name: 'Profile' })
  await c.waitFor({ timeout: 5000 })
  const r = { imitates: await c.getByTestId('imitates').count(), same: await c.getByTestId('same-name').count(), text: await c.innerText() }
  if (name === 'S4rah') await c.screenshot({ path: out + '/lookalike-card.png' })
  await a.keyboard.press('Escape')
  return r
}
const fake = await card('S4rah'), real = await card('Sarah'), bob = await card('B0b')
const checks = {
  fakeWarned: fake.imitates === 1 && fake.text.includes('Not your friend Sarah'),
  realClean: real.imitates === 0,
  bobsCounted: bob.same === 1 && bob.text.includes('2 people here'),
}
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
