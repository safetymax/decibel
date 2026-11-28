// The music bot heard by the NATIVE voice engine (like the Linux/Windows desktop app): Alice (owner) turns
// the bot on and makes an invite; tools/live/botlisten.mjs joins voice natively and types !play.
// Run: DECIBEL_YTDLP=$PWD/tools/e2e/fake-ytdlp.sh tools/e2e/voice.sh <out> tools/e2e/nativebot.mjs
import { chromium } from 'playwright'
import { spawnSync } from 'node:child_process'
const [link, base] = process.argv.slice(2)
const b = await chromium.launch()
const p = await (await b.newContext()).newPage()
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await p.evaluate(() => window.decibel.app.active.conn.request('server.config.set', { patch: { musicbot: { enabled: true } } }))
await p.waitForFunction(() => Object.values(window.decibel.app.active.profiles).some((x) => x?.bot), null, { timeout: 15000 })
const inv = await p.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
await b.close()
const r = spawnSync('node', ['../tools/live/botlisten.mjs', inv, '--plain', '--secs', '12', '--text', 'general', '--cycles', process.env.CYCLES ?? '1', '--key', '/tmp/claude-1000/nativebot-' + Date.now() + '.key'], { stdio: ['ignore', 'inherit', 'inherit'], timeout: 90000 })
process.exit(r.status ?? 1)
