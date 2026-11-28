// Sketch & guess: Alice and Bob open it, start a game; the drawer picks a word and draws; the guesser
// sees the drawing, a wrong guess shows for both, the right guess scores and reveals; the next turn
// goes to the other person. Run: tools/e2e/voice.sh <out> tools/e2e/sketch.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
setTimeout(() => { console.error('WATCHDOG sketch.mjs', JSON.stringify(checks)); process.exit(1) }, 100000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + e))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const ok_ = (pr) => pr.then(() => true, () => false)
const a = await client('Alice', link)
const bob = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
await a.evaluate(async () => window.decibel.app.active.conn.request('channel.create', { kind: 'app', name: 'sketch', app: 'sketch' }))
for (const p of [a, bob]) await p.getByRole('button', { name: 'sketch', exact: true }).click()
const F = { a: a.frameLocator('iframe.frame'), bob: bob.frameLocator('iframe.frame') }
const P = { a, bob }
await F.a.locator('#players li').nth(1).waitFor({ timeout: 10000 })
await F.a.getByRole('button', { name: 'Start the game' }).click()
// who draws?
let drawer = null
for (let i = 0; i < 30 && !drawer; i++) {
  for (const k of ['a', 'bob']) if (await F[k].getByText('Your turn to draw').count()) drawer = k
  if (!drawer) await a.waitForTimeout(200)
}
checks.someoneDraws = !!drawer
const guesser = drawer === 'a' ? 'bob' : 'a'
const word = await F[drawer].locator('.overlay .choices button').first().textContent()
await F[drawer].locator('.overlay .choices button').first().click()
checks.guesserSeesHint = await ok_(F[guesser].locator('#hint', { hasText: '_' }).waitFor({ timeout: 5000 }))
checks.drawerSeesWord = (await F[drawer].locator('#hint').textContent()) === word
// draw
const box = await F[drawer].locator('#stage').boundingBox()
const pd = P[drawer]
await pd.mouse.move(box.x + 80, box.y + 80); await pd.mouse.down()
for (let i = 1; i <= 15; i++) { await pd.mouse.move(box.x + 80 + i * 12, box.y + 80 + i * 6); await pd.waitForTimeout(20) }
await pd.mouse.up()
const inked = (f) => f.locator('#pic').evaluate((c) => { const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data; let n = 0; for (let i = 3; i < d.length; i += 4) if (d[i] > 0) n++; return n })
let seen = 0
for (let i = 0; i < 20 && seen < 100; i++) { seen = await inked(F[guesser]); await P[guesser].waitForTimeout(150) }
checks.guesserSeesDrawing = seen >= 100
// wrong guess shows for the drawer
await F[guesser].locator('#guess').fill('definitely wrong')
await F[guesser].locator('#guess').press('Enter')
checks.wrongGuessShown = await ok_(F[drawer].locator('#feed', { hasText: 'definitely wrong' }).waitFor({ timeout: 5000 }))
await P[guesser].screenshot({ path: out + '/sketch.png' })
// right guess
await F[guesser].locator('#guess').fill(word.toUpperCase() + ' ')
await F[guesser].locator('#guess').press('Enter')
checks.revealed = await ok_(F[drawer].locator('.overlay h2', { hasText: word }).waitFor({ timeout: 5000 }))
checks.scored = Number(await F[drawer].locator('#players .pts').first().textContent()) > 0
// next turn: the other person chooses
checks.nextTurn = await ok_(F[guesser].getByText('Your turn to draw').waitFor({ timeout: 12000 }))
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, word, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
