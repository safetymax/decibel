// Website screenshots of the real app (run via tools/site/shots.sh): four friends on "Friday Club".
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] })
const errs = []
const W = { width: 1280, height: 600 }

// Render original sample avatars locally. Publish via the regular profile flow.
async function setDemoProfile(p, name, id) {
  const page = await b.newPage({ viewport: { width: 256, height: 256 } })
  await page.goto(new URL('../tools/site/avatars/av'+id+'.svg', import.meta.url).href)
  const png = await page.screenshot()
  await page.close()
  await p.evaluate(async ({ data, name, id }) => {
    const app = window.decibel.app
    const bytes = Uint8Array.from(atob(data), c => c.charCodeAt(0))
    const avatar = await app.myProfile.addImage(new Blob([bytes], {type:'image/png'}))
    const accent = ['#e68c63', '#368485', '#8272c4', '#d09047'][id]
    await app.myProfile.save(app.servers, { name, accent, avatar }, {})
  }, { data: png.toString('base64'), name, id })
}

async function client(name, invite, scheme = 'dark') {
  const ctx = await b.newContext({ viewport: W, colorScheme: scheme, deviceScaleFactor: 2, permissions: ['microphone'] })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  await setDemoProfile(p, name, ['Mira', 'Jonas', 'Ana', 'Theo'].indexOf(name))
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

// Keep temporary addresses and setup links out of the public Welcome capture.
const welcome = await b.newPage({ viewport: W, deviceScaleFactor: 2, colorScheme: 'dark' })
await welcome.goto(base)
await welcome.getByRole('heading', { name: 'Create your account' }).waitFor()
await welcome.evaluate(() => document.fonts.ready)
await welcome.screenshot({ path: out + '/welcome.png' })
await welcome.close()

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

// Press kit extras (each optional: a failure is logged, the others still run).
async function shot(name, fn) {
  try { await fn(); console.error('shot ' + name + ': ok') } catch (e) { errs.push(name); console.error('shot ' + name + ' FAILED: ' + String(e).slice(0, 200)) }
}
await shot('chat-dawn', async () => {
  await theo.evaluate(() => window.decibel.debug.theme('Dawn'))
  await theo.getByRole('button', { name: 'game-night', exact: true }).first().click()
  await theo.mouse.move(W.width - 5, W.height - 5)
  await theo.waitForTimeout(800)
  await theo.screenshot({ path: out + '/chat-dawn.png' })
})
await shot('profile', async () => {
  await mira.getByRole('button', { name: 'game-night', exact: true }).first().click()
  await mira.locator('article button.author').filter({ hasText: 'Jonas' }).first().click()
  await mira.getByRole('dialog', { name: 'Profile' }).waitFor()
  await mira.waitForTimeout(700)
  await mira.screenshot({ path: out + '/profile.png' })
  await mira.keyboard.press('Escape')
})
await shot('voice', async () => {
  for (const p of [mira, jonas, ana]) {
    await p.evaluate(() => { window.decibelVoice.settings.inputMode = 'voice' })
    await p.getByRole('button', { name: /Lounge/ }).first().click()
    await p.waitForTimeout(1200)
  }
  await mira.waitForTimeout(3000)
  await mira.mouse.move(W.width - 5, W.height - 5)
  await mira.waitForFunction(() => document.querySelectorAll('[data-testid="voice-tile"]').length === 3)
  const fits = await mira.locator('[data-testid="voice-tile"]').evaluateAll(tiles =>
    tiles.every(tile => tile.getBoundingClientRect().bottom <= innerHeight && tile.getBoundingClientRect().top >= 0))
  if (!fits) errs.push('voice participants clipped')
  await mira.screenshot({ path: out + '/voice.png' })
})
await shot('home', async () => {
  await ana.getByRole('button', { name: /^Home$/ }).first().click()
  await ana.waitForTimeout(800)
  await ana.screenshot({ path: out + '/home.png' })
  await ana.getByRole('button', { name: 'Return to call' }).click()
  await ana.locator('[data-testid="voice-tile"]').first().waitFor()
})

console.log(JSON.stringify({ ok: !errs.length, errs }))
await b.close()
process.exit(errs.length ? 1 : 0)
