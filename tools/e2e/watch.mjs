// Watch Together (official app): as an app channel, Alice adds a YouTube link, both see it; nothing loads
// from YouTube before "Watch here"; play/pause/seek/next stay in sync; then as a voice activity.
// Needs internet (YouTube oEmbed + player). Run via: tools/e2e/voice.sh <out> tools/e2e/watch.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: watch.mjs took over 150 s', JSON.stringify(checks)); process.exit(1) }, 150000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
const yt = { Alice: 0, Bob: 0 }
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 900 }, permissions: ['microphone'] })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  p.on('request', (r) => { if (/youtube|ytimg|googlevideo/.test(new URL(r.url()).hostname)) yt[name]++ })
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const checks = {}
const fail = async (what, p) => { await p.screenshot({ path: out + '/watch-fail.png' }); console.error('FAIL at', what, JSON.stringify(checks), errs); process.exit(1) }
const ok_ = (pr) => pr.then(() => true, () => false)

const a = await client('Alice', link)
const bob = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
await a.evaluate(async () => window.decibel.app.active.conn.request('channel.create', { kind: 'app', name: 'watch-together', app: 'watch' }))
for (const p of [a, bob]) await p.getByRole('button', { name: 'watch-together' }).click().catch(() => fail('open channel', p))
const fa = a.frameLocator('iframe.frame'), fb = bob.frameLocator('iframe.frame')
await fa.locator('#link').waitFor({ timeout: 10000 }).catch(() => fail('app loaded', a))
await fa.locator('#link').fill('https://www.youtube.com/watch?v=aqz-KE-bpKQ')
await fa.locator('#addbtn').click()
checks.titleBoth = await ok_(Promise.all([fa, fb].map((f) => f.locator('#ntitle').filter({ hasText: /Big Buck Bunny/i }).waitFor({ timeout: 20000 }))))
checks.gateFirst = (await a.getByTestId('watch-here').count()) === 1 && (await bob.getByTestId('watch-here').count()) === 1
await a.waitForTimeout(500)
checks.noYouTubeBeforeConsent = yt.Alice === 0 && yt.Bob === 0
for (const p of [a, bob]) await p.getByTestId('watch-here').click()
const localTime = (p) => p.frameLocator('iframe.frame').locator('#tnow').textContent()
const sharedPos = (f) => f.locator('#track').getAttribute('aria-valuenow').then(Number)
// both players report playing (time from the player shows up as a duration)
checks.playingBoth = await ok_(Promise.all([fa, fb].map((f) => f.locator('#tdur').filter({ hasText: /^\d+:\d\d$/ }).waitFor({ timeout: 25000 }))))
await a.screenshot({ path: out + '/watch-channel.png' })
// Bob pauses -> Alice sees paused
await fb.locator('#pp').click()
checks.pauseSynced = await ok_(fa.locator('#pp[title="Play"]').waitFor({ timeout: 5000 }))
const pa = await sharedPos(fa), pb = await sharedPos(fb)
checks.samePosition = Math.abs(pa - pb) <= 2
// Alice jumps forward 10 s while paused -> Bob's position follows
await fa.locator('#fwd').click()
checks.seekSynced = await ok_(bob.waitForFunction(async (want) => true, pa + 10)) && await ok_((async () => { for (let i = 0; i < 20; i++) { if (Math.abs((await sharedPos(fb)) - (pa + 10)) <= 2) return; await bob.waitForTimeout(250) } throw 0 })())
// queue + next
await fb.locator('#link').fill('https://youtu.be/jNQXAC9IVRw')
await fb.locator('#addbtn').click()
checks.queued = await ok_(fa.locator('#queue .item').first().waitFor({ timeout: 15000 }))
await fa.locator('#next').click()
checks.nextSynced = await ok_(fb.locator('#ntitle').filter({ hasText: /zoo/i }).waitFor({ timeout: 8000 }))
// volume is each viewer's own: Alice turns hers down + mutes, Bob's player stays loud
const vid = (p) => p.frames().find((f) => /youtube-nocookie/.test(f.url()))?.evaluate(() => { const v = document.querySelector('video'); return v ? { vol: v.volume, muted: v.muted } : null }).catch(() => null)
await a.getByTestId('player-volume').locator('input').fill('30')
checks.volumeOwn = await ok_((async () => { for (let i = 0; i < 20; i++) { const va = await vid(a), vb2 = await vid(bob); if (va && vb2 && Math.abs(va.vol - 0.3) < 0.06 && vb2.vol > 0.9) return; await a.waitForTimeout(250) } throw JSON.stringify([await vid(a), await vid(bob)]) })())
await a.getByTestId('player-volume').locator('button').click()
checks.muteOwn = await ok_((async () => { for (let i = 0; i < 20; i++) { const va = await vid(a), vb2 = await vid(bob); if (va?.muted && vb2 && !vb2.muted) return; await a.waitForTimeout(250) } throw 0 })())
checks.volumeRemembered = await a.evaluate(() => { const s = window.decibel.app.settings; return s.appVideoVolume === 30 && s.appVideoMuted === true }).catch(() => false)
await a.getByTestId('player-volume').locator('button').click()
// --- as a voice activity ---
for (const p of [a, bob]) {
  await p.getByRole('button', { name: /Lounge/ }).first().click()
  await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 }).catch(() => fail('voice', p))
  await p.evaluate(() => { window.decibelScreen.room = true })
}
await a.getByTestId('activities').click()
await a.getByRole('menuitem', { name: /Watch Together/ }).click().catch(() => fail('start activity', a))
checks.activityBoth = await ok_(Promise.all([a, bob].map((p) => p.frameLocator('[data-testid="activity"] iframe.frame').locator('#link').waitFor({ timeout: 10000 }))))
const va = a.frameLocator('[data-testid="activity"] iframe.frame'), vb = bob.frameLocator('[data-testid="activity"] iframe.frame')
checks.freshQueue = (await va.locator('#now').isHidden()) // a new activity starts empty
await vb.locator('#link').fill('https://www.youtube.com/watch?v=aqz-KE-bpKQ')
await vb.locator('#addbtn').click()
checks.activitySynced = await ok_(va.locator('#ntitle').filter({ hasText: /Big Buck Bunny/i }).waitFor({ timeout: 15000 }))
await a.screenshot({ path: out + '/watch-voice.png' })
await a.getByTestId('activity-stop').click()
checks.stopped = await ok_(bob.locator('[data-testid="activity"]').waitFor({ state: 'detached', timeout: 5000 }))
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs, yt }))
await b.close(); process.exit(ok ? 0 : 1)
