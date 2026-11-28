// Music bot: the owner turns it on (server.config.set, like the admin panel), joins the Lounge, types
// !play in #general; the bot joins voice, its now-playing card is pinned in the voice room with buttons,
// Pause works from the card, !leave makes it leave. Uses tools/e2e/fake-ytdlp.sh (no YouTube).
// Run: DECIBEL_YTDLP=$PWD/tools/e2e/fake-ytdlp.sh tools/e2e/voice.sh <out> tools/e2e/musicbot.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
setTimeout(() => { console.error('WATCHDOG: musicbot.mjs took over 90 s', JSON.stringify(checks)); process.exit(1) }, 90000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
const ctx = await b.newContext({ viewport: { width: 1300, height: 860 }, permissions: ['microphone'] })
const p = await ctx.newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
const ok_ = (pr) => pr.then(() => true, () => false)
const fail = async (what) => { await p.screenshot({ path: out + '/musicbot-fail.png' }); console.error('FAIL at', what, JSON.stringify(checks), errs); process.exit(1) }

await p.evaluate(() => window.decibel.app.active.conn.request('server.config.set', { patch: { musicbot: { enabled: true, name: 'Tunes' } } }))
checks.botJoined = await ok_(p.waitForFunction(() => Object.values(window.decibel.app.active.profiles).some((x) => x?.bot && x?.name === 'Tunes'), null, { timeout: 15000 }))
await p.getByRole('button', { name: /Lounge/ }).first().click()
await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 }).catch(() => fail('voice'))
await p.evaluate(() => { window.decibelScreen.room = true })
await p.evaluate(async () => { const s = window.decibel.app.active; await s.send(s.channels.find((c) => c.name === 'general').id, '!play me at the zoo') })
checks.botInVoice = await ok_(p.waitForFunction(() => { const s = window.decibel.app.active; const bot = Object.entries(s.profiles).find(([, x]) => x?.bot && x?.name === 'Tunes')?.[0]; return Object.values(s.voice).some((ps) => ps.some((q) => q.token === bot)) }, null, { timeout: 15000 }))
const card = p.getByTestId('voice-card')
checks.cardShown = await ok_(card.filter({ hasText: 'Me at the zoo' }).waitFor({ timeout: 15000 }))
await p.waitForTimeout(4000)
const dbg = await p.evaluate(() => JSON.parse(JSON.stringify(window.decibelVoice.debug())))
console.error('VOICE DEBUG', JSON.stringify(dbg).slice(0, 1500))
checks.hearsBot = (dbg.stats?.recvKbps ?? 0) > 5
await p.screenshot({ path: out + '/musicbot-room.png' })
await card.getByRole('button', { name: 'Pause' }).click().catch(() => fail('pause button'))
checks.paused = await ok_(card.filter({ hasText: 'Paused' }).waitFor({ timeout: 5000 }))
checks.resumeButton = (await card.getByRole('button', { name: 'Resume' }).count()) === 1
await p.evaluate(async () => { const s = window.decibel.app.active; await s.send(s.channels.find((c) => c.name === 'general').id, '!leave') })
checks.left = await ok_(p.waitForFunction(() => { const s = window.decibel.app.active; const bot = Object.entries(s.profiles).find(([, x]) => x?.bot && x?.name === 'Tunes')?.[0]; return !Object.values(s.voice).some((ps) => ps.some((q) => q.token === bot)) }, null, { timeout: 10000 }))
checks.cardGone = await ok_(card.waitFor({ state: 'detached', timeout: 5000 }))
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
