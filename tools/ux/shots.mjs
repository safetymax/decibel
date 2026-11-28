// UX review screenshots: every main screen of the app, staged with four friends on "Friday Club",
// in Dusk and Dawn, plus a narrow window. Run via tools/ux/shots.sh <outdir>. Each shot is tried on its
// own; failures are listed (a screen that can't be reached is a finding too).
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2) // UX_ONLY=<regex> takes only matching shots
setTimeout(() => { console.error('WATCHDOG: ux shots took over 9 min', JSON.stringify({ done, failed })); process.exit(1) }, 540000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] })
const errs = [], done = [], failed = []
const W = { width: 1400, height: 860 }

async function client(name, invite, scheme = 'dark') {
  const ctx = await b.newContext({ viewport: W, colorScheme: scheme, permissions: ['microphone'] })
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
  await p.waitForTimeout(250)
}
const ONLY = process.env.UX_ONLY ? new RegExp(process.env.UX_ONLY) : null
async function shot(p, name, open) {
  if (ONLY && !ONLY.test(name)) return
  console.error('shot', name)
  try {
    await p.keyboard.press('Escape').catch(() => {})
    await Promise.race([open(), new Promise((_, rej) => setTimeout(() => rej(new Error('step took over 20 s')), 20000))])
    await p.mouse.move(W.width - 5, W.height - 5)
    await p.waitForTimeout(500)
    await p.screenshot({ path: `${out}/${name}.png` })
    done.push(name)
  } catch (e) { failed.push(`${name}: ${String(e).split('\n')[0].slice(0, 160)}`) }
}
const go = (p, f) => p.evaluate(f)

// ---- first start (a fresh device) ----
{
  const ctx = await b.newContext({ viewport: W, colorScheme: 'dark' })
  const p = await ctx.newPage()
  await shot(p, '01-first-start', async () => { await p.goto(base + '/') })
  await shot(p, '02-first-start-invite', async () => { await p.goto(base + '/?invite=' + encodeURIComponent(link)) })
  await shot(p, '03-join-dialog', async () => {
    await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Newcomer')
    await p.getByRole('button', { name: 'Create account' }).click()
    await p.getByRole('button', { name: /Claim server|Join server/ }).waitFor()
  })
  await ctx.close()
}

// ---- the staged server ----
const mira = await client('Mira', link)
const cats = await mira.evaluate(() => Object.fromEntries(window.decibel.app.active.channels.filter((c) => c.kind === 'category').map((c) => [c.name.toLowerCase(), c.id])))
const textCat = Object.entries(cats).find(([n]) => n.includes('text'))?.[1]
for (const name of ['game-night', 'music']) await req(mira, 'channel.create', { name, kind: 'text', parent_id: textCat })
await req(mira, 'channel.create', { name: 'guides', kind: 'wiki', parent_id: textCat }).catch(() => {})
await req(mira, 'channel.create', { name: 'ideas', kind: 'forum', parent_id: textCat }).catch(() => {})
await req(mira, 'channel.create', { name: 'watch-together', kind: 'app', app: 'watch' }).catch(() => {})
const invite = async () => (await req(mira, 'invite.create', { max_uses: 1 })).link
const jonas = await client('Jonas', await invite())
const ana = await client('Ana', await invite())
await say(mira, 'game-night', 'Friday plan: Valheim at 8? I can host the world again.')
await say(jonas, 'game-night', 'In. I finally fixed my mic, so no more robot voice.')
await say(ana, 'game-night', "I'll be 20 minutes late, start without me.")
await say(jonas, 'game-night', 'Can someone share their screen when we plan the base? Last time we built it in a swamp.')
await say(mira, 'game-night', "I'll share. Lounge at 8, see you there.")
// friends + a DM
for (const p of [mira, jonas]) await p.waitForFunction(() => window.decibel.app.dm?.ready && window.decibel.app.dm.routes.length > 0, null, { timeout: 20000 }).catch(() => {})
const tM = await mira.evaluate(() => window.decibel.app.dm?.token), tJ = await jonas.evaluate(() => window.decibel.app.dm?.token)
if (tM && tJ) {
  await jonas.evaluate((t) => window.decibel.app.dm.sendRequest(window.decibel.app.active, t), tM).catch(() => {})
  await mira.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'incoming', tJ, { timeout: 15000 }).catch(() => {})
  await mira.evaluate((t) => window.decibel.app.dm.accept(t), tJ).catch(() => {})
  await jonas.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'friend', tM, { timeout: 15000 }).catch(() => {})
  await jonas.evaluate((t) => window.decibel.app.dm.send(t, 'bring snacks tonight?'), tM).catch(() => {})
}
// Jonas sits in voice with a test tone
await jonas.evaluate(() => { window.decibelVoice && (window.decibelVoice.settings.testTone = true) })
await jonas.getByRole('button', { name: /Lounge/ }).first().click().catch(() => {})
await mira.waitForTimeout(1500)

async function tour(p, suffix) {
  const s = (n) => n + suffix
  await shot(p, s('10-home'), () => go(p, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } }))
  await shot(p, s('11-chat'), async () => { await go(p, () => { window.decibel.app.view = 'chat' }); await p.getByRole('button', { name: 'game-night', exact: true }).first().click() })
  await shot(p, s('12-member-card'), async () => { await p.getByRole('button', { name: 'game-night', exact: true }).first().click(); await p.locator('[aria-label="Members"]').getByText('Jonas', { exact: true }).first().click() })
  await shot(p, s('13-emoji-picker'), async () => { await p.getByRole('button', { name: 'game-night', exact: true }).first().click(); await p.getByRole('button', { name: /emoji/i }).last().click() })
  await shot(p, s('14-voice-room'), async () => { await p.getByRole('button', { name: /Lounge/ }).first().click() })
  await shot(p, s('15-wiki'), async () => { await p.getByRole('button', { name: 'guides', exact: true }).first().click() })
  await shot(p, s('16-forum'), async () => { await p.getByRole('button', { name: 'ideas', exact: true }).first().click() })
  await shot(p, s('17-app-watch'), async () => { await p.getByRole('button', { name: 'watch-together', exact: true }).first().click() })
  await shot(p, s('18-channel-settings'), async () => { await p.locator('.ch', { hasText: 'game-night' }).first().hover(); await p.getByRole('button', { name: 'Edit game-night' }).click() })
  await shot(p, s('19-invite-dialog'), async () => { await p.getByRole('button', { name: /Invite/ }).first().click() })
  await shot(p, s('20-search'), async () => { await p.getByRole('button', { name: 'game-night', exact: true }).first().click(); await p.keyboard.press('Control+f'); await p.keyboard.type('swamp'); await p.keyboard.press('Enter') })
  await shot(p, s('21-switcher'), async () => { await p.keyboard.press('Control+k') })
  await shot(p, s('30-friends'), () => go(p, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'friends' } }))
  await shot(p, s('31-dm'), () => go(p, () => { const f = Object.values(window.decibel.app.dm?.friends ?? {}).find((x) => x.state === 'friend'); window.decibel.app.view = 'home'; window.decibel.app.homeView = f ? { kind: 'dm', friend: f.account } : { kind: 'friends' } }))
  await shot(p, s('32-mentions'), () => go(p, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'mentions' } }))
  await shot(p, s('33-saved'), () => go(p, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'saved' } }))
  await shot(p, s('34-find-communities'), () => go(p, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'directories' } }))
  await shot(p, s('35-safety'), () => go(p, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'safety' } }))
  await shot(p, s('36-from-discord'), () => go(p, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'discord' } }))
  for (const sec of ['profile', 'accounts', 'privacy', 'appearance', 'notifications', 'voice', 'activity', 'access', 'keys', 'advanced', 'whatsnew', 'about'])
    await shot(p, s('40-settings-' + sec), () => go(p, (sec) => window.decibel.app.openSettings(sec), sec))
  for (const tab of ['Overview', 'Join & safety', 'Limits & storage', 'Channels', 'Roles', 'Invites', 'Welcome', 'Webhooks', 'Emoji', 'Sounds', 'Reports', 'Bans', 'Audit log', 'From Discord'])
    await shot(p, s('50-server-' + tab.toLowerCase().replace(/[^a-z]+/g, '-')), async () => { await go(p, () => { window.decibel.app.view = 'admin' }); await p.getByRole('button', { name: tab, exact: true }).first().click() })
}
await tour(mira, '')
// Dawn (light) for the main screens
await go(mira, () => window.decibel.debug.theme('Dawn'))
for (const [n, f] of [['10-home', () => go(mira, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } })],
  ['11-chat', async () => { await go(mira, () => { window.decibel.app.view = 'chat' }); await mira.getByRole('button', { name: 'game-night', exact: true }).first().click() }],
  ['14-voice-room', async () => { await mira.getByRole('button', { name: /Lounge/ }).first().click() }],
  ['40-settings-appearance', () => go(mira, () => window.decibel.app.openSettings('appearance'))],
  ['50-server-overview', () => go(mira, () => { window.decibel.app.view = 'admin' })]]) await shot(mira, n + '-dawn', f)
await go(mira, () => window.decibel.debug.theme('Dusk'))
// narrow window
await mira.setViewportSize({ width: 900, height: 700 })
await shot(mira, '11-chat-narrow', async () => { await go(mira, () => { window.decibel.app.view = 'chat' }); await mira.getByRole('button', { name: 'game-night', exact: true }).first().click() })
await shot(mira, '12-chat-narrow-members', () => mira.getByTestId('members-toggle').click())
await mira.getByTestId('members-toggle').click({ timeout: 2000 }).catch(() => {})
await shot(mira, '10-home-narrow', () => go(mira, () => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } }))

console.log(JSON.stringify({ done: done.length, failed, errs }, null, 1))
await b.close()
process.exit(0)
