// Text chat in voice channels: Alice and Bob join Lounge, Alice opens the call's Chat and posts a link; Bob sees
// the "new messages" dot on Chat, opens it and replies; the messages stay in the voice channel, not in #general.
// Run via tools/e2e/voice.sh <out> tools/e2e/voicechat.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required', '--auto-select-desktop-capture-source=Entire screen'] })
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
const a = await client('Alice', link)
const c = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
for (const p of [a, c]) {
  await p.getByRole('button', { name: /Lounge/ }).first().click()
  await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
}
await a.getByRole('button', { name: /^Chat/ }).click()
await a.getByRole('complementary', { name: 'Voice channel chat' }).locator('textarea').fill('build is up: https://example.com/build')
await a.getByRole('complementary', { name: 'Voice channel chat' }).locator('textarea').press('Enter')
const dot = await c.locator('.room .newdot').waitFor({ timeout: 10000 }).then(() => true, () => false)
await c.getByRole('button', { name: /^Chat/ }).click()
const panel = c.getByRole('complementary', { name: 'Voice channel chat' })
const seen = await panel.locator('.msg', { hasText: 'build is up' }).waitFor({ timeout: 10000 }).then(() => true, () => false)
await panel.locator('textarea').fill('thanks, downloading')
await panel.locator('textarea').press('Enter')
const back = await a.getByRole('complementary', { name: 'Voice channel chat' }).locator('.msg', { hasText: 'thanks, downloading' }).waitFor({ timeout: 10000 }).then(() => true, () => false)
await c.screenshot({ path: out + '/voicechat.png' })
const inGeneral = await c.evaluate(() => { const s = window.decibel.app.active; const g = s.channels.find((x) => x.name === 'general').id; return (s.messages[g] ?? []).some((m) => m.body.includes('build is up')) })
const ok = dot && seen && back && !inGeneral && !errs.length
console.log(JSON.stringify({ ok, dot, seen, back, inGeneral, errs }))
await b.close()
process.exit(ok ? 0 : 1)
