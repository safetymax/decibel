// Clips: Alice shares (canvas stub) with "Let watchers save clips"; Bob watches, turns clips on, saves
// the last seconds; the file plays (duration > 1 s) and Alice sees "Bob saved a clip". A share without
// the permission shows no clip button. Run via: tools/e2e/voice.sh <out> tools/e2e/clips.mjs
import { chromium } from 'playwright'
import { readFileSync } from 'node:fs'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: clips.mjs took over 120 s'); process.exit(1) }, 120000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
async function client(name, invite, stub) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 }, permissions: ['microphone'], acceptDownloads: true })
  if (stub) await ctx.addInitScript(() => {
    navigator.mediaDevices.getDisplayMedia = async () => {
      const cv = Object.assign(document.createElement('canvas'), { width: 640, height: 360 })
      const g = cv.getContext('2d'); let n = 0
      setInterval(() => { g.fillStyle = `hsl(${(n++ * 7) % 360} 60% 50%)`; g.fillRect(0, 0, 640, 360) }, 50)
      return cv.captureStream(20)
    }
  })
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
const checks = {}
const fail = async (what, p) => { await p.screenshot({ path: out + '/clips-fail.png' }); console.error('FAIL at', what, JSON.stringify(checks), errs); process.exit(1) }
const a = await client('Alice', link, true)
const bob = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
for (const p of [a, bob]) {
  await p.getByRole('button', { name: /Lounge/ }).first().click()
  await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 }).catch(() => fail('voice', p))
}
const aliceTok = await a.evaluate(() => window.decibel.app.active.you.token)
// 1. share WITHOUT clips: Bob sees no clip button
await a.getByRole('button', { name: 'Share your screen' }).click()
await a.getByRole('menuitem', { name: /720p, 30 fps/ }).click()
await a.waitForFunction(() => window.decibelScreen.sharing === '720p30', null, { timeout: 15000 }).catch(() => fail('share', a))
await bob.evaluate((t) => window.decibelScreen.watch(t), aliceTok)
await bob.waitForFunction(() => [...document.querySelectorAll('.room .tile.stream video')].some((v) => v.videoWidth > 0), null, { timeout: 15000 }).catch(() => fail('watch', bob))
await bob.locator('.tile.stream').first().hover()
checks.noButtonWithout = (await bob.getByRole('button', { name: /Keep clips/ }).count()) === 0
await a.evaluate(() => window.decibelScreen.stopShare())
await bob.waitForTimeout(800)
// 2. share WITH clips
await a.getByRole('button', { name: 'Share your screen' }).click()
await a.getByLabel(/Let watchers save clips/).check()
await a.getByRole('menuitem', { name: /720p, 30 fps/ }).click()
await a.waitForFunction(() => window.decibelScreen.sharing === '720p30', null, { timeout: 15000 }).catch(() => fail('share 2', a))
await bob.evaluate((t) => window.decibelScreen.watch(t), aliceTok)
await bob.waitForFunction(() => [...document.querySelectorAll('.room .tile.stream video')].some((v) => v.videoWidth > 0), null, { timeout: 15000 }).catch(() => fail('watch 2', bob))
const tile = bob.locator('.tile.stream').first()
await tile.hover()
await bob.getByRole('button', { name: /Keep clips/ }).click().catch(() => fail('keep clips', bob))
await bob.waitForTimeout(4000)
await tile.hover()
const dl = bob.waitForEvent('download', { timeout: 10000 })
await bob.getByRole('button', { name: /Save the last/ }).click()
const file = await (await dl).path()
const bytes = readFileSync(file)
checks.fileSize = bytes.length > 1000 // a solid-colour test video compresses to very little
checks.plays = await bob.evaluate(async (b64) => {
  const blob = new Blob([Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))], { type: 'video/webm' })
  const v = document.createElement('video'); v.muted = true; v.src = URL.createObjectURL(blob)
  await new Promise((r, j) => { v.onloadedmetadata = r; v.onerror = j; setTimeout(r, 5000) })
  if (v.duration === Infinity) { v.currentTime = 1e9; await new Promise((r) => { v.ontimeupdate = r; setTimeout(r, 3000) }) }
  return v.duration > 1 || v.currentTime > 1
}, bytes.toString('base64'))
checks.noteForSharer = await a.getByText(/Bob saved a clip of your screen/).waitFor({ timeout: 5000 }).then(() => true, () => false)
await tile.screenshot({ path: out + '/clips-tile.png' })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
