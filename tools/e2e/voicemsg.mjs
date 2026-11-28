// Voice messages: record (test tone, no real mic), cancel, record again, send; the message shows the
// player with a waveform drawn from the WAV, the server keeps kind 'voice', playback runs.
// Run via: tools/e2e/voice.sh <out> tools/e2e/voicemsg.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: voicemsg.mjs took over 60 s'); process.exit(1) }, 60000).unref()
const b = await chromium.launch({ args: ['--autoplay-policy=no-user-gesture-required'] }); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e))); p.on('console', (m) => { if (m.type() === 'warning' && m.text().includes('voice')) errs.push(m.text()) })
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
await p.evaluate(() => {
  window.decibelVoice.settings.testTone = true // records a 440 Hz tone instead of a mic
  const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id)
})
const checks = {}
process.on('unhandledRejection', async (e) => { console.error('FAIL', String(e).slice(0, 200), JSON.stringify(checks), errs); try { await p.screenshot({ path: out + '/voicemsg-fail.png' }) } catch {} process.exit(1) })
const step = (s) => console.error('step', s)
// 1. cancel leaves nothing behind
await p.getByTitle('Record a voice message').click()
await p.locator('.rec .time').waitFor({ timeout: 5000 })
await p.waitForTimeout(600)
await p.getByTitle('Cancel (Esc)').click()
checks.cancelled = (await p.locator('.rec').count()) === 0
step('cancel ok')
// 2. record ~1.5 s and send
const before = await p.locator('.vn').count()
await p.getByTitle('Record a voice message').click()
await p.waitForFunction(() => document.querySelector('.rec .time')?.textContent?.startsWith('0:01'), null, { timeout: 8000 })
await p.waitForTimeout(500)
await p.locator('.rec').screenshot({ path: out + '/voicemsg-recording.png' })
const hs = await p.evaluate(() => [...document.querySelectorAll('.rec .meter i')].map((i) => i.style.height)); step('meter ' + hs.slice(-6).join(',')); checks.meterMoves = hs.some((h) => parseFloat(h) > 20)
step('recorded'); await p.getByTitle('Send voice message (Enter)').click()
await p.waitForFunction((n) => document.querySelectorAll('.vn').length > n, before, { timeout: 8000 }).catch(async (e) => { await p.screenshot({ path: out + '/voicemsg-fail.png' }); console.error('FAIL no player', await p.locator('.composer .note').allTextContents()); process.exit(1) })
step('player shown')
const vn = p.locator('.vn').last()
await p.waitForFunction(() => { const v = [...document.querySelectorAll('.vn')].pop(); return v && !v.querySelector('.play').disabled }, null, { timeout: 8000 }).catch(async () => {
  const dbg = await p.evaluate(async () => { const s = window.decibel.app.active; const m = Object.values(s.messages).flat().filter((m) => m.attachments?.some((a) => a.kind === 'voice')).pop(); if (!m) return 'no voice msg'; const a = m.attachments[0]; const r = await fetch(s.fileUrl(a.hash)); const b = new Uint8Array(await r.arrayBuffer()); return { a, status: r.status, len: b.length, head: String.fromCharCode(...b.slice(0, 16)) } })
  console.error('FAIL play disabled', JSON.stringify(dbg), await p.locator('.vn').last().evaluate((v) => JSON.stringify({ src: v.querySelector('audio').src, bars: [...v.querySelectorAll('.wave span')].slice(0, 5).map((s) => s.style.height), n: document.querySelectorAll('.vn').length })), await p.locator('.vn').last().textContent()); process.exit(1) })
checks.kindVoice = await p.evaluate(() => { const s = window.decibel.app.active; const ms = Object.values(s.messages).flat(); return ms.some((m) => m.attachments?.some((a) => a.kind === 'voice')) })
checks.duration = /^0:0[12]$/.test((await vn.locator('.t').textContent()).trim())
checks.waveform = await vn.evaluate((v) => new Set([...v.querySelectorAll('.wave span')].map((s) => s.style.height)).size > 1 || [...v.querySelectorAll('.wave span')].every((s) => parseFloat(s.style.height) > 50))
await vn.locator('.play').click()
await p.waitForTimeout(700)
checks.plays = await vn.evaluate((v) => v.querySelector('audio').currentTime > 0.2)
await vn.screenshot({ path: out + '/voicemsg-player.png' })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
