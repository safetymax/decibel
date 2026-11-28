// Stage channels: Alice (owner) turns Lounge into a stage in its settings; Bob joins as audience,
// raises his hand from the voice bar, Alice sees the hand and invites him up, Bob steps down.
// Run via: tools/e2e/voice.sh <out> tools/e2e/stage.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: stage.mjs took over 120 s'); process.exit(1) }, 120000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 }, permissions: ['microphone'] })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  await p.evaluate(() => { window.decibelVoice.settings.testTone = true })
  return p
}
const checks = {}
const fail = async (what, p) => { await p.screenshot({ path: out + '/stage-fail.png' }); console.error('FAIL at', what, JSON.stringify(checks), errs); process.exit(1) }
const a = await client('Alice', link)
const bob = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
// Alice: Lounge settings -> Stage
await a.evaluate(async () => { const s = window.decibel.app.active; const c = s.channels.find((c) => c.name === 'Lounge'); await s.conn.request('channel.update', { id: c.id, stage: true, user_limit: 0 }) })
for (const p of [a, bob]) {
  await p.getByRole('button', { name: /Lounge/ }).first().click()
  await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 }).catch(() => fail('voice', p))
}
const me = (p) => p.evaluate(() => window.decibelVoice.me())
checks.aliceSpeaker = !(await me(a)).listener
checks.bobListener = await bob.waitForFunction(() => window.decibelVoice.me()?.listener === true, null, { timeout: 5000 }).then(() => true, () => false)
checks.audienceNote = (await bob.getByText("You're in the audience").count()) === 1
await bob.getByRole('button', { name: 'Raise hand' }).first().click()
checks.handSeen = await a.locator('.audience .handmark').waitFor({ timeout: 5000 }).then(() => true, () => false)
await a.evaluate(() => { window.decibelScreen.room = true })
await a.locator('.room').screenshot({ path: out + '/stage-room.png' }).catch(() => {})
await a.locator('.audience').getByRole('button', { name: 'Invite to speak' }).click().catch(() => fail('invite', a))
checks.bobSpeaks = await bob.waitForFunction(() => { const m = window.decibelVoice.me(); return m && !m.listener && !m.hand }, null, { timeout: 5000 }).then(() => true, () => false)
await bob.evaluate(() => { window.decibelScreen.room = true })
await bob.getByRole('button', { name: 'Step down' }).click().catch(() => fail('step down', bob))
checks.steppedDown = await bob.waitForFunction(() => window.decibelVoice.me()?.listener === true, null, { timeout: 5000 }).then(() => true, () => false)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
