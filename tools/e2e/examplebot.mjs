// The docs' example bot (examples/bot-hello) against a real server: it joins with an invite, answers
// !hello with a button, and reacts when Alice presses it. Run: tools/e2e/voice.sh <out> tools/e2e/examplebot.mjs
import { chromium } from 'playwright'
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
let bot
const done = (ok) => { bot?.kill(); console.log(JSON.stringify({ ok, checks, log: log.slice(-600) })); process.exit(ok ? 0 : 1) }
setTimeout(() => { console.error('WATCHDOG'); done(false) }, 60000).unref()
const b = await chromium.launch()
const p = await (await b.newContext()).newPage()
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
const inv = await p.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const dir = path.resolve('../examples/bot-hello')
checks.libInSync = fs.readFileSync(path.join(dir, 'decibel-bot.mjs'), 'utf8') === fs.readFileSync(path.resolve('../sdk/bot/decibel-bot.mjs'), 'utf8') // cp sdk/bot/decibel-bot.mjs examples/bot-hello/
const keyFile = path.join(out, 'example-bot.key')
for (const f of [keyFile, keyFile + '.joined']) fs.rmSync(f, { force: true })
let log = ''
bot = spawn('node', [process.env.EXAMPLE ?? 'bot.mjs'], { cwd: dir, env: { ...process.env, DECIBEL_INVITE: inv, DECIBEL_PLAIN: '1', DECIBEL_KEY_FILE: keyFile } })
bot.stdout.on('data', (d) => (log += d)); bot.stderr.on('data', (d) => (log += d))
const ok_ = (pr) => pr.then(() => true, () => false)
checks.botOnline = await ok_(p.waitForFunction(() => Object.values(window.decibel.app.active.profiles).some((x) => x?.bot && x?.name === 'Hello Bot'), null, { timeout: 15000 }))
await p.getByRole('button', { name: 'general' }).click()
await p.evaluate(async () => { const s = window.decibel.app.active; await s.send(s.channels.find((c) => c.name === 'general').id, '!hello') })
const btn = p.getByTestId('msg-buttons').getByRole('button', { name: 'Wave back' })
checks.replyWithButton = await ok_(btn.waitFor({ timeout: 10000 }))
await btn.click().catch(() => {})
checks.pressHandled = await ok_(p.getByText('waved back.').waitFor({ timeout: 10000 }))
await p.screenshot({ path: out + '/examplebot.png' })
await b.close()
done(Object.values(checks).every(Boolean))
