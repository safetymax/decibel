// Website screenshots of the real app (run via tools/site/shots.sh): four friends on "Friday Club".
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch()
const errs = []
const W = { width: 1280, height: 600 }

async function client(name, invite, scheme = 'dark') {
  const ctx = await b.newContext({ viewport: W, colorScheme: scheme, deviceScaleFactor: 2 })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const req = (p, m, a) => p.evaluate(([m, a]) => window.decibel.app.active.conn.request(m, a), [m, a])
async function say(p, channel, text) {
  await p.getByRole('button', { name: channel, exact: true }).first().click()
  const box = p.getByPlaceholder('Message #' + channel)
  await box.fill(text)
  await box.press('Enter')
  await p.waitForTimeout(350)
}
async function lastId(p, channel) {
  return p.evaluate((name) => {
    const s = window.decibel.app.active
    const ch = s.channels.find((c) => c.name === name)
    const list = s.messages[ch.id] || []
    return list[list.length - 1]?.id
  }, channel)
}

const mira = await client('Mira', link)
// The dev server seeds categories, channels and a few offline demo members; add ours inside them.
const cats = await mira.evaluate(() => Object.fromEntries(window.decibel.app.active.channels.filter((c) => c.kind === 'category').map((c) => [c.name.toLowerCase(), c.id])))
const textCat = Object.entries(cats).find(([n]) => n.includes('text'))?.[1]
for (const name of ['game-night', 'music', 'screenshots']) await req(mira, 'channel.create', { name, kind: 'text', parent_id: textCat })
const invite = async () => (await req(mira, 'invite.create', { max_uses: 1 })).link
const jonas = await client('Jonas', await invite())
const ana = await client('Ana', await invite())
const theo = await client('Theo', await invite())

await say(mira, 'game-night', 'Friday plan: Valheim at 8? I can host the world again.')
await say(jonas, 'game-night', 'In. I finally fixed my mic, so no more robot voice.')
await say(ana, 'game-night', 'I\'ll be 20 minutes late, start without me. Saving the boat for me though.')
await req(jonas, 'react.toggle', { message_id: await lastId(jonas, 'game-night'), emoji: '⛵' })
await req(mira, 'react.toggle', { message_id: await lastId(mira, 'game-night'), emoji: '⛵' })
await say(theo, 'game-night', 'Can someone share their screen when we plan the base? Last time we built it in a swamp.')
await req(ana, 'react.toggle', { message_id: await lastId(ana, 'game-night'), emoji: '😂' })
await req(jonas, 'react.toggle', { message_id: await lastId(jonas, 'game-night'), emoji: '😂' })
await say(mira, 'game-night', 'I\'ll share. Lounge at 8, see you there.')
await mira.waitForTimeout(800)

// Mira's view, dark (Dusk).
await mira.getByRole('button', { name: 'game-night', exact: true }).first().click()
await mira.mouse.move(W.width - 5, W.height - 5)
await mira.waitForTimeout(600)
await mira.screenshot({ path: out + '/chat.png' })

console.log(JSON.stringify({ ok: !errs.length, errs }))
await b.close()
process.exit(errs.length ? 1 : 0)
