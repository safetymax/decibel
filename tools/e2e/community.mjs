// Polls + events through the UI. Run via tools/e2e/voice.sh <out> tools/e2e/community.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
await a.getByRole('button', { name: 'general' }).click()
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
await c.getByRole('button', { name: 'general' }).click()
// Poll via the dialog.
await a.getByRole('button', { name: 'Create a poll' }).click()
await a.getByPlaceholder('What should we play tonight?').fill('What do we play?')
await a.getByPlaceholder('Answer 1').fill('Minecraft')
await a.getByPlaceholder('Answer 2').fill('Valheim')
await a.getByRole('button', { name: 'Post poll' }).click()
await c.locator('.poll').waitFor({ timeout: 10000 })
await c.locator('.poll .opt', { hasText: 'Valheim' }).click()
await a.waitForFunction(() => { const s = window.decibel.app.active; return Object.values(s.messages).flat().some((m) => m.poll?.options[1].count === 1) }, null, { timeout: 10000 })
await a.waitForTimeout(400)
await a.locator('.poll').screenshot({ path: out + '/poll.png' })
// Event via the dialog; Bob RSVPs.
await a.getByRole('button', { name: /^Events/ }).click()
await a.getByRole('button', { name: 'Plan an event' }).click()
await a.getByPlaceholder('Gaming night').fill('Gaming night')
await a.getByRole('button', { name: 'Plan it' }).click()
await c.waitForFunction(() => window.decibel.app.active.events.some((e) => e.title === 'Gaming night'), null, { timeout: 10000 })
await c.getByRole('button', { name: /^Events/ }).click()
await c.getByRole('button', { name: "I'm going" }).click()
await a.waitForFunction(() => window.decibel.app.active.events[0]?.going.length === 2, null, { timeout: 10000 })
await a.waitForTimeout(300)
await a.screenshot({ path: out + '/events.png' })
console.log(JSON.stringify({ ok: !errs.length, errs }))
await b.close()
process.exit(errs.length ? 1 : 0)
