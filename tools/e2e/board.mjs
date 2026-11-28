// Board (official whiteboard): Alice draws, Bob sees the stroke (live + saved); a sticky note with text
// syncs; undo removes Alice's last; a fresh viewer loads everything; clear empties it.
// Run: tools/e2e/voice.sh <out> tools/e2e/board.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
setTimeout(() => { console.error('WATCHDOG board.mjs', JSON.stringify(checks)); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + e)); p.on('console', (m) => { if (m.type() === 'error') errs.push(name + ' console: ' + m.text()) })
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
await a.evaluate(async () => window.decibel.app.active.conn.request('channel.create', { kind: 'app', name: 'board', app: 'board' }))
for (const p of [a, bob]) await p.getByRole('button', { name: 'board', exact: true }).click()
const fa = a.frameLocator('iframe.frame'), fb = bob.frameLocator('iframe.frame')
await fa.locator('#ink').waitFor({ timeout: 10000 })
await fb.locator('#ink').waitFor({ timeout: 10000 })
checks.twoHere = await ok_(fa.locator('#who', { hasText: '2 here' }).waitFor({ timeout: 8000 }))
// pixel count of dark ink on a canvas (inside the frame)
const inked = (f, id = 'ink') => f.locator('#' + id).evaluate((c) => { const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data; let n = 0; for (let i = 3; i < d.length; i += 4) if (d[i] > 0) n++; return n })
const box = await fa.locator('#stage').boundingBox()
await a.mouse.move(box.x + 100, box.y + 100)
await a.mouse.down()
for (let i = 1; i <= 20; i++) { await a.mouse.move(box.x + 100 + i * 15, box.y + 100 + i * 8); await a.waitForTimeout(25) }
checks.liveOnBob = (await inked(fb, 'live')) > 50 // still drawing: Bob sees it on the live layer
await a.mouse.up()
checks.savedOnBob = await ok_(bob.waitForFunction(() => true, null, { timeout: 100 }).then(async () => { for (let i = 0; i < 20; i++) { if ((await inked(fb)) > 200) return; await bob.waitForTimeout(200) } throw 0 }))
// a note
await fa.locator('[data-tool="note"]').click()
await a.mouse.click(box.x + 600, box.y + 300)
await fa.locator('.note textarea').first().waitFor({ timeout: 5000 })
await fa.locator('.note textarea').first().fill('Plan: build a castle')
await fa.locator('.note textarea').first().blur()
checks.noteOnBob = await ok_(bob.waitForFunction(() => true).then(async () => { for (let i = 0; i < 25; i++) { if ((await fb.locator('.note textarea').first().inputValue().catch(() => '')) === 'Plan: build a castle') return; await bob.waitForTimeout(200) } throw 0 }))
await a.screenshot({ path: out + '/board.png' })
// a third viewer (reload) sees everything
await bob.reload(); await bob.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await bob.getByRole('button', { name: 'board', exact: true }).click()
const fb2 = bob.frameLocator('iframe.frame')
checks.reloadSees = await ok_(fb2.locator('.note textarea').first().waitFor({ timeout: 8000 })) && (await inked(fb2)) > 200
// undo (Alice's last = the note edit... undo until the note text is gone is fine; just check undo works)
const before = await fb2.locator('.note').count()
await fa.locator('#undo').click(); await fa.locator('#undo').click(); await fa.locator('#undo').click()
checks.undo = await ok_(bob.waitForFunction(() => true).then(async () => { for (let i = 0; i < 25; i++) { if ((await fb2.locator('.note').count()) < before || before === 0) return; await bob.waitForTimeout(200) } throw 0 }))
// draw again so clear has something to remove, then the two-step Clear
await fa.locator('[data-tool="pen"]').click()
await a.mouse.move(box.x + 200, box.y + 200); await a.mouse.down(); await a.mouse.move(box.x + 400, box.y + 260, { steps: 10 }); await a.mouse.up()
for (let i = 0; i < 20 && (await inked(fb2)) === 0; i++) await bob.waitForTimeout(200)
checks.drewAgain = (await inked(fb2)) > 0
if (!checks.drewAgain) console.log('DEBUG alice ink', await inked(fa), 'msg', await fa.locator('#msg').textContent(), 'tool', await fa.locator('#stage').getAttribute('class'))
await fa.locator('#clear').click()
checks.asksFirst = (await fa.locator('#clear').textContent()) === 'Clear for everyone?'
await fa.locator('#clear').click()
checks.cleared = await ok_(bob.waitForFunction(() => true).then(async () => { for (let i = 0; i < 25; i++) { if ((await inked(fb2)) === 0) return; await bob.waitForTimeout(200) } throw 0 }))
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
