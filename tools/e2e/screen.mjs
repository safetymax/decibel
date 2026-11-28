// Voice room + screen share: clicking a voice channel opens the call in the main area; Alice and
// Carol share (Chromium's fake screen); Bob clicks Live, then watches the second stream too (two
// videos at once), focuses one, goes back to chat and returns; a sharer stops and the tile goes.
// Run via tools/e2e/voice.sh <out> tools/e2e/screen.mjs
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
const invite = async () => a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const a = await client('Alice', link)
const c = await client('Bob', await invite())
const d = await client('Carol', await invite())
const res = {}
async function share(p) {
  await p.getByRole('button', { name: /Lounge/ }).first().click()
  await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
  await p.getByRole('button', { name: 'Share your screen' }).click()
  await p.getByRole('menuitem', { name: /1080p, 30 fps/ }).click()
  await p.waitForFunction(() => window.decibelScreen.sharing === '1080p30', null, { timeout: 15000 }).catch(() => {})
}
await share(a)
res.roomOpen = await a.locator('.room').count()
res.youSharing = await a.getByText('You are sharing').count()
// The streamer sees their own stream (local preview), can hide it and bring it back.
await a.waitForFunction(() => [...document.querySelectorAll('.room .tile.stream video')].some((v) => v.videoWidth > 0), null, { timeout: 10000 }).catch(() => {})
res.selfPreview = await a.evaluate(() => [...document.querySelectorAll('.room .tile.stream')].filter((t) => t.textContent.includes('Your screen') && t.querySelector('video')?.videoWidth > 0).length)
await a.locator('.tile.stream', { hasText: 'Your screen' }).hover()
await a.getByRole('button', { name: 'Hide my preview' }).click()
res.previewHidden = (await a.locator('.tile.stream', { hasText: 'Your screen' }).count()) === 0
await a.getByRole('button', { name: 'Show my preview' }).click()
await a.waitForTimeout(1200)
res.previewBack = await a.evaluate(() => [...document.querySelectorAll('.room .tile.stream')].filter((t) => t.textContent.includes('Your screen') && t.querySelector('video')?.videoWidth > 0).length)
await a.screenshot({ path: out + '/room-self-preview.png' })
await share(d)
// Bob (not in voice) clicks Live next to Alice: joins, the room opens with her stream.
await c.waitForTimeout(800)
res.liveTags = await c.getByRole('button', { name: 'Live', exact: true }).count()
await c.getByRole('button', { name: 'Live', exact: true }).first().click()
await c.waitForFunction(() => [...document.querySelectorAll('.room video')].some((v) => v.videoWidth > 0), null, { timeout: 20000 }).catch(() => {})
// Watch Carol's too: two videos at once.
await c.getByRole('button', { name: 'Watch stream' }).click()
await c.waitForFunction(() => [...document.querySelectorAll('.room video')].filter((v) => v.videoWidth > 0 && v.currentTime > 0.3).length === 2, null, { timeout: 20000 }).catch(() => {})
res.videos = await c.evaluate(() => [...document.querySelectorAll('.room video')].map((v) => v.videoWidth))
await c.screenshot({ path: out + '/room-two-streams.png' })
// Focus one, then back to the grid.
res.focusBig = await c.locator('.focus .tile.big').count()
await c.locator('header').getByRole('button', { name: /Show all/ }).click()
res.gridAfter = await c.locator('.grid .tile.stream').count()
await c.screenshot({ path: out + '/room-grid.png' })
// Back to chat keeps watching; Show returns.
await c.getByRole('button', { name: 'Back to chat' }).click()
res.chat = await c.locator('textarea').count()
res.watchRow = await c.getByText(/Watching Alice, Carol|Watching Carol, Alice/).count()
await c.getByRole('button', { name: 'Show', exact: true }).click()
res.back = await c.locator('.room').count()
// Clicking a text channel leaves the room view (still in voice).
await c.getByRole('button', { name: 'general' }).click()
res.textHidesRoom = (await c.locator('.room').count()) === 0 && (await c.evaluate(() => window.decibelVoice.status)) === 'connected'
await c.getByRole('button', { name: /Lounge/ }).first().click()
// Alice stops: her tile goes, Carol's stays.
await a.locator('.bar').getByRole('button', { name: 'Stop sharing your screen' }).first().click()
await c.waitForFunction(() => document.querySelectorAll('.room .tile.stream').length === 1, null, { timeout: 10000 }).catch(() => {})
res.streamsAfterStop = await c.locator('.room .tile.stream').count()
res.relay = await a.evaluate(async () => (await window.decibel.app.active.conn.request('voice.screen.stats', {})).shares.map((s) => ({ q: s.quality, w: s.watchers.length })))
const ok = res.roomOpen === 1 && res.youSharing === 1 && res.selfPreview === 1 && res.previewHidden && res.previewBack === 1 && res.liveTags === 2 && res.videos.length === 2 && res.videos.every((w) => w > 0) && res.focusBig === 1 && res.gridAfter === 2
  && res.chat > 0 && res.watchRow === 1 && res.back === 1 && res.textHidesRoom && res.streamsAfterStop === 1 && res.relay.length === 1 && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
