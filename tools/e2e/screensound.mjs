// Screen share sound: Alice ticks "Share sound" and shares (getDisplayMedia stubbed with a canvas +
// 440 Hz tone, headless has no real screen audio); Bob clicks Live and gets one stream with video
// AND sound, a mute button and volume; muting mutes the element. Alice's own preview stays muted.
// Run via tools/e2e/voice.sh <out> tools/e2e/screensound.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: screensound.mjs took over 120 s'); process.exit(1) }, 120000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
async function client(name, invite, stub) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 }, permissions: ['microphone'] })
  if (stub) await ctx.addInitScript(() => {
    navigator.mediaDevices.getDisplayMedia = async (c) => {
      const cv = Object.assign(document.createElement('canvas'), { width: 640, height: 360 })
      const g = cv.getContext('2d'); let n = 0
      setInterval(() => { g.fillStyle = `hsl(${(n++ * 7) % 360} 60% 50%)`; g.fillRect(0, 0, 640, 360) }, 50)
      const s = cv.captureStream(20)
      if (c?.audio) { const ac = new AudioContext(); const o = ac.createOscillator(); const d = ac.createMediaStreamDestination(); o.connect(d); o.start(); s.addTrack(d.stream.getAudioTracks()[0]) }
      window.__askedAudio = !!c?.audio
      return s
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
const fail = async (what, p) => { await p.screenshot({ path: out + '/screensound-fail.png' }); console.error('FAIL at', what, JSON.stringify(checks), errs); process.exit(1) }
const a = await client('Alice', link, true)
const bob = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
for (const p of [a, bob]) {
  await p.getByRole('button', { name: /Lounge/ }).first().click()
  await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 }).catch(() => fail('voice', p))
}
await a.getByRole('button', { name: 'Share your screen' }).click()
checks.offByDefault = !(await a.getByLabel(/Share sound/).isChecked())
await a.getByLabel(/Share sound/).check()
await a.locator('.pick').screenshot({ path: out + '/screensound-picker.png' })
await a.getByRole('menuitem', { name: /720p, 30 fps/ }).click()
await a.waitForFunction(() => window.decibelScreen.sharing === '720p30', null, { timeout: 15000 }).catch(() => fail('share', a))
checks.askedAudio = await a.evaluate(() => window.__askedAudio === true)
checks.markedSound = await bob.waitForFunction(() => { const s = window.decibel.app.active; return Object.values(s.voice).flat().some((p) => p.share_audio) }, null, { timeout: 8000 }).then(() => true, () => false)
await bob.evaluate((tok) => window.decibelScreen.watch(tok), await a.evaluate(() => window.decibel.app.active.you.token))
await bob.waitForFunction(() => [...document.querySelectorAll('.room .tile.stream video')].some((v) => v.srcObject?.getAudioTracks().length && v.videoWidth > 0), null, { timeout: 15000 }).catch(() => fail('bob stream with sound', bob))
checks.bothTracks = true
checks.notMuted = await bob.evaluate(() => [...document.querySelectorAll('.room .tile.stream video')].some((v) => v.srcObject?.getAudioTracks().length && !v.muted))
// sound really arrives: the remote audio track's level via WebAudio
checks.audioFlows = await bob.evaluate(async () => {
  const v = [...document.querySelectorAll('.room .tile.stream video')].find((x) => x.srcObject?.getAudioTracks().length)
  const ac = new AudioContext(); const an = ac.createAnalyser(); ac.createMediaStreamSource(new MediaStream(v.srcObject.getAudioTracks())).connect(an)
  const buf = new Float32Array(an.fftSize)
  for (let i = 0; i < 30; i++) { await new Promise((r) => setTimeout(r, 100)); an.getFloatTimeDomainData(buf); if (buf.some((x) => Math.abs(x) > 0.01)) return true }
  return false
})
const tile = bob.locator('.tile.stream').first()
await tile.hover()
await bob.getByRole('button', { name: 'Mute the stream' }).click()
checks.mutes = await bob.evaluate(() => [...document.querySelectorAll('.room .tile.stream video')].some((v) => v.srcObject?.getAudioTracks().length && v.muted))
await tile.screenshot({ path: out + '/screensound-tile.png' })
checks.ownPreviewMuted = await a.evaluate(() => [...document.querySelectorAll('.room .tile.stream video')].every((v) => v.muted))
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
