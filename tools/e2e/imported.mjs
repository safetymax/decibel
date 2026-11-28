// Moved (from Discord) messages: the --dev server seeds #old-discord with messages by "lea" and "tom".
// 1) Chat shows them with their Discord names, a 'from Discord' tag, an initial instead of a picture.
// 2) Bob joins as "Lea"; Alice (owner) opens Server settings > From Discord: Lea is pre-picked for
//    "lea"; "This is them" moves the messages to Bob (live on Bob's screen too, tag kept). Undo works.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/imported.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: imported.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
  return p
}
const openOld = (p) => p.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'old-discord').id) })
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const bob = await client('Lea', inv)
await openOld(a); await openOld(bob)
await bob.getByText('raid tonight at 8?').waitFor({ timeout: 8000 })
const main = bob.locator('main')
const checks = {
  names: (await main.locator('.meta .author').allInnerTexts()).join(',') === 'lea,tom,lea',
  tags: await main.getByText('from Discord', { exact: true }).count() === 3,
  noWebhookTag: await main.getByText('Webhook', { exact: true }).count() === 0,
}
await bob.screenshot({ path: out + '/imported-1.png' })
// Alice: Server settings > From Discord.
await a.evaluate(() => { window.decibel.app.view = 'admin' })
await a.getByRole('button', { name: 'From Discord' }).click()
const sel = a.getByRole('combobox', { name: 'Who is lea here' })
await sel.waitFor({ timeout: 5000 })
checks.guessed = (await sel.locator('option:checked').innerText()) === 'Lea'
await a.screenshot({ path: out + '/imported-admin.png' })
await a.getByRole('button', { name: 'This is them' }).first().click()
await a.getByText('is Lea').waitFor({ timeout: 5000 }).catch(() => errs.push('no assigned row'))
// Bob sees his own name on the old messages now (live), tag kept.
await bob.waitForFunction(() => [...document.querySelectorAll('main .meta .author')].filter((e) => e.innerText.includes('Lea')).length === 2, null, { timeout: 5000 }).catch(() => errs.push('bob view not updated'))
checks.movedLive = (await main.locator('.meta .author').allInnerTexts()).join(',') === 'Lea,tom,Lea'
checks.tagKept = await main.getByText('from Discord', { exact: true }).count() === 3
await bob.screenshot({ path: out + '/imported-2.png' })
await a.getByRole('button', { name: 'Undo' }).click()
await bob.waitForFunction(() => [...document.querySelectorAll('main .meta .author')].map((e) => e.innerText).join(',') === 'lea,tom,lea', null, { timeout: 5000 }).then(() => (checks.undo = true), () => (checks.undo = false))
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
