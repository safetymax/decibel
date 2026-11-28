// The website's Bot cookbook (site/src/content/dev/cookbook.md) against a real server: every recipe is
// taken straight from the page, so the docs can't drift from what works. Welcome greets a new member,
// Dice answers !roll, Roles hands out a role from a button, Reminder answers after 1 s.
// Run: tools/e2e/voice.sh <out> tools/e2e/cookbook.mjs
import { chromium } from 'playwright'
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}, bots = []
let log = ''
const done = (ok) => { bots.forEach((b) => b.kill()); console.log(JSON.stringify({ ok, checks, log: log.slice(-1500) })); process.exit(ok ? 0 : 1) }
setTimeout(() => { console.error('WATCHDOG'); done(false) }, 120000).unref()

const md = fs.readFileSync(path.resolve('../site/src/content/dev/cookbook.md'), 'utf8')
const recipes = [...md.matchAll(/```js\n([\s\S]*?)```/g)].map((m) => m[1])
checks.fourRecipes = recipes.length === 4
const ok_ = (pr) => pr.then(() => true, () => false)

const b = await chromium.launch()
async function client(name, invite) {
  const p = await (await b.newContext()).newPage()
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
const req = (call, data) => a.evaluate(([c, d]) => window.decibel.app.active.conn.request(c, d), [call, data])
const invite = async (extra = {}) => (await req('invite.create', { max_uses: 1, ...extra })).link
// The roles recipe needs a bot role with Manage roles (bit 9) above the game role.
const botRole = (await req('role.create', { name: 'Bots', position: 20, perms: String(1 << 9) })).role
await req('role.create', { name: 'Valheim', position: 2 })

const names = ['Doorbell', 'Dice', 'Roles', 'Reminder']
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'cookbook-'))
for (const [i, code] of recipes.entries()) {
  const dir = path.join(tmp, 'r' + i)
  fs.mkdirSync(dir)
  fs.copyFileSync(path.resolve('../sdk/bot/decibel-bot.mjs'), path.join(dir, 'decibel-bot.mjs'))
  fs.symlinkSync(path.resolve('../examples/bot-hello/node_modules'), path.join(dir, 'node_modules'))
  // only difference to the page: the local --dev test server speaks plain ws://
  fs.writeFileSync(path.join(dir, 'bot.mjs'), code.replace('new Bot({ invite: process.env.DECIBEL_INVITE,', 'new Bot({ invite: process.env.DECIBEL_INVITE, plain: true,'))
  const inv = await invite(names[i] === 'Roles' ? { role_id: botRole.id } : {})
  const p = spawn('node', ['bot.mjs'], { cwd: dir, env: { ...process.env, DECIBEL_INVITE: inv } })
  p.stdout.on('data', (d) => (log += `[${names[i]}] ${d}`)); p.stderr.on('data', (d) => (log += `[${names[i]}] ${d}`))
  bots.push(p)
}
checks.botsOnline = await ok_(a.waitForFunction((n) => n.every((name) => Object.values(window.decibel.app.active.profiles).some((x) => x?.bot && x?.name === name)), names, { timeout: 30000 }))
await a.getByRole('button', { name: 'general' }).first().click()
const say = (text) => a.evaluate(async (t) => { const s = window.decibel.app.active; await s.send(s.channels.find((c) => c.name === 'general').id, t) }, text)

// Welcome: Bob joins
const bob = await client('Bob', await invite())
checks.welcome = await ok_(a.getByText(/Welcome, @Bob! Say hi/).waitFor({ timeout: 10000 }))
const said = (re) => ok_(a.waitForFunction((src) => Object.values(window.decibel.app.active.messages).flat().some((m) => new RegExp(src).test(m?.body ?? '')), re.source, { timeout: 10000 }))
// Dice
await say('!roll 2d6')
checks.dice = await said(/^\d+ \+ \d+ = \*\*\d+\*\*$/)
// Roles: press Valheim, Alice gets the role
await say('!roles')
const btn = a.getByTestId('msg-buttons').getByRole('button', { name: 'Valheim' })
await btn.waitFor({ timeout: 10000 }).catch(() => {})
await btn.click().catch(() => {})
checks.roleGiven = await said(/> got \*\*Valheim\*\*\.$/)
// Reminder
await say('!remind 1s stretch')
checks.reminder = await said(/> reminder: stretch$/)
await a.screenshot({ path: out + '/cookbook.png' })
await bob.close()
await b.close()
fs.rmSync(tmp, { recursive: true, force: true })
done(Object.values(checks).every(Boolean))
