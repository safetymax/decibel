// Soundboard: Alice turns it on and adds a (loud) sound in Server settings > Sounds (the app calms it,
// the server accepts it), both join voice, Bob plays it from the voice bar, Alice's app gets it.
// Run via tools/e2e/voice.sh <out> tools/e2e/soundboard.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required'] })
const errs = []
const watchdog = setTimeout(() => { console.log(JSON.stringify({ ok: false, errs: ['watchdog'] })); process.exit(1) }, 120000)
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 }, permissions: ['microphone'] })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
// A loud 1.2 s stereo 44.1 kHz WAV: the app must turn it into a calm mono clip the server accepts.
function loudWav() {
  const rate = 44100, n = Math.round(rate * 1.2), ch = 2
  const buf = Buffer.alloc(44 + n * ch * 2)
  buf.write('RIFF', 0); buf.writeUInt32LE(36 + n * ch * 2, 4); buf.write('WAVEfmt ', 8)
  buf.writeUInt32LE(16, 16); buf.writeUInt16LE(1, 20); buf.writeUInt16LE(ch, 22); buf.writeUInt32LE(rate, 24)
  buf.writeUInt32LE(rate * ch * 2, 28); buf.writeUInt16LE(ch * 2, 32); buf.writeUInt16LE(16, 34); buf.write('data', 36); buf.writeUInt32LE(n * ch * 2, 40)
  for (let i = 0; i < n; i++) for (let c = 0; c < ch; c++) buf.writeInt16LE(Math.round(32000 * Math.sin((2 * Math.PI * 330 * i) / rate)), 44 + (i * ch + c) * 2)
  return buf
}
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
// Off by default: no board button.
await a.evaluate(() => { window.decibelVoice.settings.testTone = true })
await a.getByRole('button', { name: /Lounge/ }).first().click()
await a.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
const boardBefore = await a.getByRole('button', { name: 'Soundboard' }).count()
// Turn it on and add a sound through Server settings > Sounds.
await a.evaluate(() => window.decibel.app.active.conn.request('server.config.set', { patch: { voice: { soundboard: true } } }))
await a.waitForFunction(() => window.decibel.app.active.soundboard === true, null, { timeout: 8000 })
await a.evaluate(() => { window.decibel.app.view = 'admin' })
await a.getByRole('button', { name: 'Sounds', exact: true }).click()
a.once('dialog', (d) => d.accept('Drum roll'))
await a.locator('input[type=file][accept^="audio"]').setInputFiles({ name: 'loud.wav', mimeType: 'audio/wav', buffer: loudWav() })
await a.waitForFunction(() => window.decibel.app.active.sounds.some((s) => s.name === 'Drum roll'), null, { timeout: 15000 })
await a.screenshot({ path: out + '/sounds-admin.png' })
await a.evaluate(() => { window.decibel.app.view = 'chat' })
// Bob joins voice and plays it from the board.
await c.evaluate(() => { window.decibelVoice.settings.testTone = true })
await c.getByRole('button', { name: /Lounge/ }).first().click()
await c.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
await c.getByRole('button', { name: 'Soundboard' }).click()
await c.locator('.board .snd', { hasText: 'Drum roll' }).click()
await a.waitForFunction(() => window.decibelVoice.lastSound?.name === 'Drum roll', null, { timeout: 8000 })
const by = await a.evaluate(() => window.decibelVoice.lastSound.by)
const note = await a.locator('.sound-note').first().textContent({ timeout: 3000 }).catch(() => '')
// Right away again: the 3 s limit shows a calm message on the board.
await c.locator('.board .snd', { hasText: 'Drum roll' }).click()
await c.locator('.board .err').waitFor({ timeout: 5000 })
const limitMsg = await c.locator('.board .err').textContent()
await c.screenshot({ path: out + '/soundboard.png' })
const ok = boardBefore === 0 && !!by && /Bob played Drum roll/.test(note) && /Wait a moment/.test(limitMsg ?? '') && !errs.length
console.log(JSON.stringify({ ok, boardBefore, note, limitMsg, errs }))
clearTimeout(watchdog); await b.close(); process.exit(ok ? 0 : 1)
