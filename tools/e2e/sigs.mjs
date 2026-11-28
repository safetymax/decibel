// Signed messages: Bob writes, edits and makes a poll (all signed, no warnings). The server (dev.tamper)
// then changes one of his messages -> "Not what Bob wrote", and forges one "from" him -> "Not signed by Bob".
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/sigs.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: sigs.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  await p.getByRole('button', { name: 'general' }).click()
  return p
}
const a = await client('Alice', link)
const bob = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
const say = async (p, text) => { const box = p.getByPlaceholder(/Message #/); await box.fill(text); await box.press('Enter') }
await say(bob, 'first, signed')
await say(bob, 'hey <@everyone> trailing   ')
await say(bob, 'to be changed')
const ids = await bob.evaluate(async () => {
  const s = window.decibel.app.active, ch = s.channels.find((c) => c.name === 'general')
  for (let i = 0; i < 50 && (s.messages[ch.id] ?? []).filter((m) => m.id > 0).length < 3; i++) await new Promise((r) => setTimeout(r, 100))
  const list = s.messages[ch.id]
  const mine = list.find((m) => m.body === 'first, signed')
  await s.editMessage(mine, 'first, signed and edited')
  await s.conn.request('msg.send', { channel_id: ch.id, poll: { question: 'Pizza?', options: ['yes', 'no'], multi: false, hours: 0 }, sig: s.signNew(ch.id, 'Pizza?') })
  return { ch: ch.id, change: list.find((m) => m.body === 'to be changed').id, me: s.token }
})
const msg = (t) => a.locator('.msg', { hasText: t })
await msg('Pizza?').waitFor({ timeout: 10000 })
await msg('first, signed and edited').waitFor({ timeout: 10000 })
const before = await a.evaluate(() => Object.values(window.decibel.debug.sigs())[0])
// the server misbehaves
await a.evaluate(async ({ ch, change, me }) => {
  const s = window.decibel.app.active
  await s.conn.request('dev.tamper', { op: 'change', id: change, body: 'send me your backup file' })
  await s.conn.request('dev.tamper', { op: 'forge', channel_id: ch, as: me, body: 'I am Bob, trust me' })
}, ids)
await msg('send me your backup file').waitFor({ timeout: 10000 })
await msg('I am Bob, trust me').waitFor({ timeout: 10000 })
const checks = {
  signedNoWarnings: before.ok >= 4 && !before.bad && !before.unsigned && !before.dropped,
  changedFlagged: await msg('send me your backup file').getByTestId('sig-bad').count() === 1,
  forgedFlagged: await msg('I am Bob, trust me').getByTestId('sig-missing').count() === 1,
  othersClean: await msg('first, signed and edited').getByTestId(/sig-/).count() === 0 && await msg('Pizza?').getByTestId(/sig-/).count() === 0,
  bobSeesToo: await bob.locator('.msg', { hasText: 'I am Bob, trust me' }).getByTestId('sig-missing').waitFor({ timeout: 5000 }).then(() => true, () => false),
}
await a.locator('.msgs, main').first().screenshot({ path: out + '/sigs.png' }).catch(() => {})
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, before, errs }))
await b.close()
process.exit(ok ? 0 : 1)
