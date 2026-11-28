import { chromium } from 'playwright'
const [linkA, linkB, base, out] = process.argv.slice(2)
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.dm?.ready && window.decibel.app.dm.routes.length > 0, null, { timeout: 30000 })
  return p
}
const alice = await client('Alice', linkA)
const bob = await client('Bob', linkB)
// Bob makes a friend link on the Friends page.
await bob.getByRole('button', { name: 'Home' }).click()
await bob.locator('nav button.nv', { hasText: /Friends/ }).first().click()
await bob.getByRole('button', { name: 'Make my friend link' }).click()
const link = await bob.locator('input.mono').inputValue()
// Alice pastes it.
await alice.getByRole('button', { name: 'Home' }).click()
await alice.locator('nav button.nv', { hasText: /Friends/ }).first().click()
await alice.getByPlaceholder(/Paste a friend link/).fill(link)
await alice.getByRole('button', { name: 'Send request' }).click()
await alice.waitForSelector('text=Friend request sent to Bob', { timeout: 15000 })
await alice.screenshot({ path: out + '/fl-1-alice.png' })
// Bob accepts.
await bob.getByRole('tab', { name: /Requests/ }).click()
await bob.getByRole('button', { name: 'Accept' }).click()
await alice.waitForFunction(() => Object.values(window.decibel.app.dm.friends).some((f) => f.state === 'friend'), null, { timeout: 15000 })
await alice.evaluate(async () => { const dm = window.decibel.app.dm; await dm.send(Object.keys(dm.friends)[0], 'hi Bob, we share no server!') })
await bob.waitForFunction(() => Object.values(window.decibel.app.dm.messages).flat().some((m) => m.text.includes('share no server')), null, { timeout: 15000 })
await bob.evaluate(async () => { const dm = window.decibel.app.dm; await dm.send(Object.keys(dm.friends)[0], 'and it still works') })
await alice.waitForFunction(() => Object.values(window.decibel.app.dm.messages).flat().some((m) => m.text === 'and it still works'), null, { timeout: 15000 })
await alice.locator('.dmr', { hasText: 'Bob' }).click()
await alice.waitForTimeout(500)
await alice.screenshot({ path: out + '/fl-2-dm.png' })
const shared = await alice.evaluate(() => window.decibel.app.servers.map((s) => s.hostPort))
console.log(JSON.stringify({ aliceServers: shared, errors: errs }))
await b.close()
process.exit(errs.length ? 1 : 0)
