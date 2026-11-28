// Group DMs (M3b): Alice is friends with Bob and Cara; Bob and Cara are NOT friends. Alice creates a
// group in the UI; all three talk (Bob <-> Cara goes through group mailboxes); edits, reactions; Cara leaves.
// Run via tools/e2e/voice.sh <out> tools/e2e/group.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
// page.waitForFunction treats an async predicate's promise as truthy (it always "passes"):
// async checks poll page.evaluate instead.
async function waitEval(p, fn, arg, ms = 12000) {
  for (const end = Date.now() + ms; Date.now() < end; await new Promise((r) => setTimeout(r, 500)))
    if (await p.evaluate(fn, arg).catch(() => false)) return true
  return false
}
const b = await chromium.launch(); const errs = []
const pages = {}
// Fail fast: never hang a test run. After 150 s print each client's DM log and stop.
setTimeout(async () => {
  for (const [n, p] of Object.entries(pages)) console.error(n, JSON.stringify(await p.evaluate(() => window.decibel.app.dm?.log.slice(-15)).catch(() => 'n/a')))
  console.error('WATCHDOG: group.mjs took over 150 s'); process.exit(1)
}, 150000).unref()
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  pages[name] = p
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 12000 })
  await p.waitForFunction(() => window.decibel.app.dm?.ready && window.decibel.app.dm.routes.length > 0, null, { timeout: 20000 })
  return p
}
const inv = async (p) => p.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const a = await client('Alice', link)
const bob = await client('Bob', await inv(a))
const cara = await client('Cara', await inv(a))
const tok = (p) => p.evaluate(() => window.decibel.app.dm.token)
const [tA, tB, tC] = [await tok(a), await tok(bob), await tok(cara)]
await bob.waitForTimeout(800)
async function befriend(p, q, tq, tp) {
  const r = await p.evaluate(async (t) => { try { await window.decibel.app.dm.sendRequest(window.decibel.app.active, t); return 'ok' } catch (e) { return String(e?.message ?? e) } }, tq)
  if (r !== 'ok') errs.push('request: ' + r)
  await q.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'incoming', tp, { timeout: 20000 })
  await q.evaluate((t) => window.decibel.app.dm.accept(t), tp)
  await p.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'friend', tq, { timeout: 20000 })
}
await befriend(a, bob, tB, tA)
await befriend(a, cara, tC, tA)
// Alice: Home > + (New group) > pick both > Create.
await a.getByRole('button', { name: 'Home' }).click()
await a.getByRole('button', { name: 'New group' }).click()
await a.getByPlaceholder('e.g. Friday raid').fill('Raid night')
await a.getByRole('dialog', { name: 'New group' }).getByText('Bob').click()
await a.getByRole('dialog', { name: 'New group' }).getByText('Cara').click()
await a.getByRole('button', { name: /Create group \(3\)/ }).click()
const gid = await a.waitForFunction(() => Object.keys(window.decibel.app.dm.groups)[0], null, { timeout: 10000 }).then((h) => h.jsonValue())
// Everyone gets the group, joins, and Alice republishes with all routes.
const joined = (p) => p.waitForFunction((g) => { const x = window.decibel.app.dm.groups[g]; return x && x.members.length === 3 && x.members.every((m) => m.routes.length > 0) }, gid, { timeout: 25000 }).then(() => true, () => false)
const t0 = Date.now()
const ok1 = [await joined(a), await joined(bob), await joined(cara)]
console.error('join took', Date.now() - t0, 'ms')
if (!ok1.every(Boolean)) errs.push('join: ' + ok1)
console.error('joined', ok1)
const peerState = await bob.evaluate((t) => window.decibel.app.dm.friends[t]?.state, tC)
// Bob writes in the UI; Cara (not his friend) and Alice get it.
await bob.getByRole('button', { name: 'Home' }).click()
await bob.locator('.dmr', { hasText: 'Raid night' }).click()
await bob.getByPlaceholder('Message Raid night').fill('who brings the potions?')
await bob.getByPlaceholder('Message Raid night').press('Enter')
const got = (p, text) => p.waitForFunction(([g, t]) => (window.decibel.app.dm.messages['g:' + g] ?? []).some((m) => m.text === t), [gid, text], { timeout: 12000 }).then(() => true, () => false)
const r1 = [await got(cara, 'who brings the potions?'), await got(a, 'who brings the potions?')]
console.error('r1', r1)
// Cara answers Bob directly in the group (peer session via the group mailbox).
await cara.evaluate((g) => window.decibel.app.dm.sendGroup(g, 'me, I have twelve'), gid)
const r2 = [await got(bob, 'me, I have twelve'), await got(a, 'me, I have twelve')]
console.error('r2', r2)
// Reaction from Alice on Cara's message reaches Bob; Cara edits her message.
await a.evaluate((g) => { const dm = window.decibel.app.dm; const m = dm.messages['g:' + g].find((x) => x.text === 'me, I have twelve'); return dm.groupAction(g, m.id, { emoji: '👍' }) }, gid)
await cara.evaluate((g) => { const dm = window.decibel.app.dm; const m = dm.messages['g:' + g].find((x) => x.text === 'me, I have twelve'); return dm.groupAction(g, m.id, { edit: 'me, I have thirteen' }) }, gid)
const r3 = await bob.waitForFunction((g) => { const m = (window.decibel.app.dm.messages['g:' + g] ?? []).find((x) => x.text === 'me, I have thirteen'); return !!m && Object.values(m.reactions ?? {}).some((w) => w.length === 1) }, gid, { timeout: 12000 }).then(() => true, () => false)
console.error('r3', r3)
await bob.waitForTimeout(500)
await bob.screenshot({ path: out + '/group-bob.png' })
// Files: Bob attaches a picture in the UI; Cara (not his friend) and Alice get it decrypted.
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAHElEQVR42mP8z8Dwn4EIwDiqkL4KGRkZiVYIAKjFBgn3nVJZAAAAAElFTkSuQmCC', 'base64')
await bob.locator('input[type=file]').setInputFiles({ name: 'map.png', mimeType: 'image/png', buffer: png })
await bob.getByPlaceholder('Message Raid night').fill('the map')
await bob.getByPlaceholder('Message Raid night').press('Enter')
const gotFile = (p) => waitEval(p, async (g) => { const dm = window.decibel.app.dm; const m = (dm.messages['g:' + g] ?? []).find((x) => x.text === 'the map'); if (!m?.att?.[0] || m.att[0].state !== 'ready') return false; const f = await dm.fileBytes(m.att[0].sha); return f?.bytes.length === 84 }, gid)
const r5 = [await gotFile(cara), await gotFile(a)]
if (!r5.every(Boolean)) errs.push('group file: ' + r5)
// Cara leaves: Alice and Bob see it, Bob forgets Cara (no shared group).
await cara.evaluate((g) => window.decibel.app.dm.leaveGroup(g), gid)
const r4 = await bob.waitForFunction(([g, t]) => { const x = window.decibel.app.dm.groups[g]; return x && x.members.length === 2 && !x.members.some((m) => m.account === t) }, [gid, tC], { timeout: 12000 }).then(() => true, () => false)
const caraGone = await cara.evaluate((g) => !window.decibel.app.dm.groups[g], gid)
const ok = r5.every(Boolean) && ok1.every(Boolean) && peerState === 'peer' && r1.every(Boolean) && r2.every(Boolean) && r3 && r4 && caraGone && !errs.length
console.log(JSON.stringify({ ok, ok1, peerState, r1, r2, r3, r4, caraGone, errs, bobLog: ok ? undefined : await bob.evaluate(() => window.decibel.app.dm.log.slice(-12)) }))
await b.close()
process.exit(ok ? 0 : 1)
