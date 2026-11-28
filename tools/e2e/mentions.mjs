// Mentions inbox: Alice mentions Bob and replies to him while Bob's app is closed. After Bob reopens,
// Home shows the mentions (restored from the server, not just this session), Home > Mentions lists
// them as unread; opening one marks the channel read, and after another reload they stay read.
// Run via tools/e2e/voice.sh <out> tools/e2e/mentions.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 } })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const send = (p, ch, body, extra = {}) => p.evaluate(async ([ch, body, extra]) => { const s = window.decibel.app.active; const id = s.channels.find((x) => x.name === ch).id
  for (let i = 0; i < 8; i++) { try { return (await s.conn.request('msg.send', { channel_id: id, body, ...extra })).message.id } catch (e) { await new Promise((r) => setTimeout(r, (e?.retry_ms ?? 800) + 100)) } } }, [ch, body, extra])
const ready = (p) => p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
const a = await client('Alice', link)
const c = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
const tB = await c.evaluate(() => window.decibel.app.active.token)
await c.getByRole('button', { name: 'general' }).click()
const mine = await send(c, 'random', 'who is around tonight?')
await c.waitForTimeout(700) // read marks saved
// Bob closes the app (leaves to a blank page), Alice writes.
await c.goto('about:blank')
await send(a, 'general', `hey <@${tB}> are you in?`)
await send(a, 'random', 'me!', { reply_to: mine })
await send(a, 'general', 'plain message')
// Bob opens Decibel again.
await c.goto(base + '/')
await ready(c)
const restored = await c.waitForFunction(() => window.decibel.app.active.mentions.some((m) => m.body === 'me!'), null, { timeout: 10000 }).then(() => true, () => false)
await c.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } })
await c.getByRole('complementary', { name: 'Home navigation' }).getByRole('button', { name: /^Mentions/ }).click()
await c.getByTestId('mentions-inbox').locator('.mrow').first().waitFor({ timeout: 8000 })
const listed = await c.getByTestId('mentions-inbox').locator('.mrow').allInnerTexts()
const unreadRows = await c.getByTestId('mentions-inbox').locator('.mrow.unread').allInnerTexts() // Bob reopened on #general, so only the #random reply is still unread
await c.screenshot({ path: out + '/mentions-inbox.png' })
// Open the newest (the reply in #random); then #general too.
await c.getByTestId('mentions-inbox').locator('.mrow', { hasText: 'me!' }).click()
await c.waitForTimeout(500)
const inRandom = await c.evaluate(() => { const s = window.decibel.app.active; return s.channels.find((x) => x.id === window.decibel.app.activeChannel[s.hostPort])?.name })
await c.getByRole('button', { name: 'general' }).click()
await c.waitForTimeout(900)
const afterOpen = await c.evaluate(() => window.decibel.app.active.mentions.length)
await c.reload()
await ready(c)
await c.waitForTimeout(1500)
const afterReload = await c.evaluate(() => window.decibel.app.active.mentions.length)
const ok = restored && listed.length === 2 && unreadRows.length === 1 && unreadRows[0].includes('me!') && listed[0].includes('me!') && listed[1].includes('are you in?') && inRandom === 'random' && afterOpen === 0 && afterReload === 0 && !errs.length
console.log(JSON.stringify({ ok, restored, listed, unreadRows, inRandom, afterOpen, afterReload, errs }))
await b.close()
process.exit(ok ? 0 : 1)
