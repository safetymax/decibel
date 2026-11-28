// Linked channels: a second dev server "Sister" (7714). Alice (owner of the test server) makes a link
// code in #general's settings; Sam (owner of Sister) pastes it in his #general. Messages, edits and
// deletes go both ways with a "via" tag; the channel shows "Linked with ..."; unlinking stops it.
// Run via: tools/e2e/voice.sh <out> tools/e2e/linked.mjs
import { chromium } from 'playwright'
import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
const kids = []
const T = mkdtempSync(join(tmpdir(), 'decibel-link-'))
const bye = (code) => { for (const k of kids) try { k.kill() } catch {} try { rmSync(T, { recursive: true, force: true }) } catch {} process.exit(code) }
setTimeout(() => { console.error('WATCHDOG: linked.mjs took over 120 s', JSON.stringify(checks)); bye(1) }, 120000).unref()
process.on('uncaughtException', (e) => { console.error(e); bye(1) }); process.on('unhandledRejection', (e) => { console.error(e); bye(1) })
// the second server
writeFileSync(T + '/decibel.toml', '[server]\nname = "Sister"\n')
const sister = await new Promise((ok, no) => {
  const k = spawn('../data/decibel-dev', ['--dev', '--listen', '127.0.0.1:7714', '--data', T, '--config', T + '/decibel.toml'], { stdio: ['ignore', 'pipe', 'pipe'] })
  kids.push(k)
  let log = ''
  const on = (d) => { log += d; const m = log.match(/decibel:\/\/127\.0\.0\.1:7714[^\s]*/); if (m && /listening|dev: http/.test(log)) ok(m[0]) }
  k.stdout.on('data', on); k.stderr.on('data', on)
  setTimeout(() => no(new Error('sister did not start: ' + log.slice(-400))), 15000)
})
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
  await p.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id) })
  return p
}
const a = await client('Alice', link)
const s = await client('Sam', sister)
async function settings(p) {
  await p.locator('.ch', { hasText: 'general' }).first().hover()
  await p.getByRole('button', { name: 'Edit general' }).click()
  return p.getByTestId('link-section')
}
// Alice makes the code
const la = await settings(a)
await la.getByTestId('link-make').click()
const code = await la.getByLabel('Link code', { exact: true }).inputValue()
checks.code = code.startsWith('decibel-link+http://127.0.0.1:7711/')
await a.screenshot({ path: out + '/linked-offer.png' })
await a.getByRole('button', { name: 'Cancel' }).click()
// Sam pastes it
const ls = await settings(s)
await ls.getByLabel('Their link code').fill(code)
await s.screenshot({ path: out + '/linked-paste.png' })
await ls.getByTestId('link-accept').click({ timeout: 8000 })
checks.linkedSam = await ls.getByText(/Linked with/).waitFor({ timeout: 10000 }).then(() => true, () => false)
await s.getByRole('button', { name: 'Cancel' }).click()
checks.headerBoth = await Promise.all([a, s].map((p) => p.getByTestId('linked-note').waitFor({ timeout: 5000 }).then(() => true, () => false))).then((r) => r.every(Boolean))
// messages both ways
const say = async (p, text) => { const box = p.getByPlaceholder(/Message #/); await box.fill(text); await box.press('Enter') }
await say(a, 'Hello sisters, game night at 8?')
const onSam = s.locator('.msg', { hasText: 'Hello sisters, game night at 8?' })
checks.aToS = await onSam.waitFor({ timeout: 10000 }).then(() => true, () => false)
checks.viaTag = (await s.locator('.hooktag', { hasText: 'via Friday' }).count() + await s.locator('.hooktag', { hasText: /via/ }).count()) > 0
await say(s, 'Count us in!')
checks.sToA = await a.locator('.msg', { hasText: 'Count us in!' }).waitFor({ timeout: 10000 }).then(() => true, () => false)
await s.screenshot({ path: out + '/linked-chat.png' })
// edit on A reaches Sam
const mine = a.locator('.msg', { hasText: 'Hello sisters' }).last()
const id = await a.evaluate(() => { const s = window.decibel.app.active; return s.messages[s.channels.find((c) => c.name === 'general').id].findLast((m) => m.body.startsWith('Hello sisters')).id })
await a.evaluate((id) => window.decibel.app.active.conn.request('msg.edit', { id, body: 'Hello sisters, game night at 9!' }), id)
checks.editSynced = await s.locator('.msg', { hasText: 'game night at 9!' }).waitFor({ timeout: 10000 }).then(() => true, () => false)
await a.evaluate((id) => window.decibel.app.active.conn.request('msg.delete', { id }), id)
checks.deleteSynced = await s.locator('.msg', { hasText: 'game night at 9!' }).waitFor({ state: 'detached', timeout: 10000 }).then(() => true, () => false)
// Sam mutes the link: Alice's messages stop showing there, then unmutes
const lmu = await settings(s)
await lmu.getByTestId("link-mute").click()
checks.muteNote = await lmu.getByTestId('link-muted').waitFor({ timeout: 5000 }).then(() => true, () => false)
await s.getByRole('button', { name: 'Cancel' }).click()
await say(a, 'nobody hears this')
await a.waitForTimeout(1500)
checks.mutedDropped = await s.locator('.msg', { hasText: 'nobody hears this' }).count() === 0
const ls2 = await settings(s)
await ls2.getByRole('button', { name: 'Unmute this link' }).click()
checks.unmuted = await ls2.getByTestId('link-muted').waitFor({ state: 'detached', timeout: 5000 }).then(() => true, () => false)
await s.getByRole('button', { name: 'Cancel' }).click()
// Alice unlinks: both sides drop the note
const la2 = await settings(a)
a.once('dialog', (d) => d.accept())
await la2.getByRole('button', { name: 'Unlink' }).click()
await a.getByRole('button', { name: 'Cancel' }).click()
checks.unlinked = await Promise.all([a, s].map((p) => p.getByTestId('linked-note').waitFor({ state: 'detached', timeout: 10000 }).then(() => true, () => false))).then((r) => r.every(Boolean))
void mine
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
bye(ok ? 0 : 1)
