// Home overview: Alice claims the dev server; Bob (her friend) sits in voice, mentions her and sends a
// DM; Cara writes in another channel. Checks 'Hanging out now' (voice card + friend online), the one
// inbox (rows + filter chips) and takes screenshots (dark, narrow, Dawn).
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/home.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: home.mjs took over 120 s'); process.exit(1) }, 120000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] })
const errs = []
async function client(name, invite, w = 1400, h = 860) {
  const ctx = await b.newContext({ viewport: { width: w, height: h }, permissions: ['microphone'] })
  const p = await ctx.newPage()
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
const c = await client('Bob', await inv(a))
const cara = await client('Cara', await inv(a))
const dmReady = (p) => p.waitForFunction(() => window.decibel.app.dm?.ready && window.decibel.app.dm.routes.length > 0, null, { timeout: 20000 })
await dmReady(a); await dmReady(c)
const tA = await a.evaluate(() => window.decibel.app.dm.token)
const tB = await c.evaluate(() => window.decibel.app.dm.token)
await c.evaluate((t) => window.decibel.app.dm.sendRequest(window.decibel.app.active, t), tA)
await a.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'incoming', tB, { timeout: 20000 })
await a.evaluate((t) => window.decibel.app.dm.accept(t), tB)
await c.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'friend', tA, { timeout: 20000 })

await c.evaluate(() => { window.decibelVoice.settings.testTone = true })
await c.getByRole('button', { name: /Lounge/ }).first().click()
await c.evaluate(async () => { const s = window.decibel.app.active; const ch = s.channels.find((x) => x.name === 'general'); const alice = Object.keys(s.profiles).find((t) => s.profiles[t]?.name === 'Alice'); await s.send(ch.id, 'hey <@' + alice + '>, come to Lounge? I set up the music room too') })
await c.evaluate((t) => window.decibel.app.dm.send(t, 'bring snacks'), tA)
const other = await cara.evaluate(async () => {
  const s = window.decibel.app.active
  for (const ch of s.channels.filter((x) => x.kind === 'text' && x.name !== 'general')) {
    try { await s.send(ch.id, 'anyone up for a round later?'); return ch.name } catch { /* no write permission there */ }
  }
  return null
})
if (!other) errs.push('Cara could not post anywhere')

await a.getByRole('button', { name: 'Home' }).click()
await a.waitForFunction(() => window.decibel.app.dm.friends && Object.values(window.decibel.app.dm.friends).some((f) => f.unread > 0), null, { timeout: 20000 }).catch(() => errs.push('DM never arrived'))
await a.waitForTimeout(600)
const hang = a.getByRole('region', { name: 'Hanging out now' })
const box = a.getByRole('region', { name: 'Inbox' })
const checks = {
  voiceCard: await hang.getByText('Lounge').count() > 0,
  joinButton: await hang.getByRole('button', { name: 'Join' }).count() === 1,
  friendOnline: await hang.getByRole('list', { name: 'Friends online' }).getByText('Bob').count() === 1,
  mentionRow: await box.getByText('mentioned you in #general').count() === 1,
  dmRow: await box.getByText('bring snacks').count() === 1,
  channelRow: await box.getByRole('button', { name: new RegExp(other) }).count() === 1,
}
// Bob talks (test tone): the waveform ring around his picture draws bars.
checks.waveRing = await a.waitForFunction(() => document.querySelectorAll('[aria-label="Hanging out now"] svg.bars line').length > 5, null, { timeout: 8000 }).then(() => true, () => false)
await hang.locator('.vcard').screenshot({ path: out + '/home-wave.png' })
await c.waitForTimeout(300)
await c.locator('.peer').first().screenshot({ path: out + '/sidebar-wave.png' }).catch(() => {})
await a.screenshot({ path: out + '/home-1.png' })
await box.getByRole('button', { name: /^Mentions/ }).click()
checks.mentionsFilter = (await box.locator('.rows li').count()) === 1
await box.getByRole('button', { name: /^Messages/ }).click()
checks.dmsFilter = (await box.locator('.rows li').count()) === 1 && (await box.getByText('bring snacks').count()) === 1
await box.getByRole('button', { name: /^All/ }).click()
checks.allCount = (await box.locator('.rows li').count()) === 3
// Half the first steps done -> one slim line with the next step.
checks.firstStepsFull = await a.getByText('Back up your account').count() === 1
await a.evaluate(() => window.decibel.app.set('backedUp', true))
await a.waitForTimeout(200)
checks.firstStepsSlim = await a.getByText('First steps 2 of 4').count() === 1 && await a.getByRole('button', { name: 'Add a profile picture' }).count() === 1
await a.setViewportSize({ width: 1000, height: 760 })
await a.waitForTimeout(300)
await a.screenshot({ path: out + '/home-2-narrow.png' })
await a.evaluate(async () => { const { BUILTIN_THEMES } = await import('/src/lib/theme.ts'); window.decibel.app.setTheme(BUILTIN_THEMES.find((t) => t.name === 'Dawn')) })
await a.setViewportSize({ width: 1400, height: 860 })
await a.waitForTimeout(300)
await a.screenshot({ path: out + '/home-3-dawn.png' })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errors: errs }))
await b.close()
process.exit(ok ? 0 : 1)
