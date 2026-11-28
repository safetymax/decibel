// Video + audio attachments play inline (metadata loads, seeking works via range requests), never autoplay.
// Run via tools/e2e/voice.sh <out> tools/e2e/media.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
await a.getByRole('button', { name: 'general' }).click()
await a.evaluate(async () => {
  const s = window.decibel.app.active
  const g = s.channels.find((x) => x.name === 'general').id
  // 1.5 s WebM from a canvas.
  const c = document.createElement('canvas'); c.width = 160; c.height = 90
  const x = c.getContext('2d')
  const rec = new MediaRecorder(c.captureStream(15), { mimeType: 'video/webm' })
  const parts = []; rec.ondataavailable = (e) => parts.push(e.data)
  rec.start(); let f = 0
  const t = setInterval(() => { x.fillStyle = `hsl(${f++ * 10},60%,50%)`; x.fillRect(0, 0, 160, 90) }, 66)
  await new Promise((r) => setTimeout(r, 1500)); rec.stop(); clearInterval(t)
  await new Promise((r) => (rec.onstop = r))
  const vid = new Blob(parts, { type: 'video/webm' })
  // 1 s of a quiet 440 Hz tone as WAV.
  const n = 8000, buf = new ArrayBuffer(44 + n * 2), v = new DataView(buf)
  const w = (o, s) => [...s].forEach((ch, i) => v.setUint8(o + i, ch.charCodeAt(0)))
  w(0, 'RIFF'); v.setUint32(4, 36 + n * 2, true); w(8, 'WAVE'); w(12, 'fmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true)
  v.setUint32(24, 8000, true); v.setUint32(28, 16000, true); v.setUint16(32, 2, true); v.setUint16(34, 16, true); w(36, 'data'); v.setUint32(40, n * 2, true)
  for (let i = 0; i < n; i++) v.setInt16(44 + i * 2, Math.sin(i / 8000 * 2 * Math.PI * 440) * 2000, true)
  const wav = new Blob([buf], { type: 'audio/wav' })
  const up1 = await s.upload(vid, 'file', 'clip.webm'), up2 = await s.upload(wav, 'file', 'tone.wav')
  await s.send(g, 'clip and tone', [{ hash: up1.hash, name: 'clip.webm' }, { hash: up2.hash, name: 'tone.wav' }])
})
await a.waitForSelector('video', { timeout: 10000 })
await a.waitForFunction(() => document.querySelector('video')?.readyState >= 1 && document.querySelector('audio')?.readyState >= 1, null, { timeout: 10000 }).catch(() => errs.push('metadata did not load'))
const st = await a.evaluate(() => { const v = document.querySelector('video'), au = document.querySelector('audio'); return { vPaused: v.paused, aPaused: au.paused, aDur: au.duration, vAuto: v.autoplay } })
const range = await a.evaluate(async () => { const src = document.querySelector('audio').src; const r = await fetch(src, { headers: { Range: 'bytes=0-9' } }); return r.status })
await a.screenshot({ path: out + '/media.png' })
const ok = st.vPaused && st.aPaused && !st.vAuto && Math.abs(st.aDur - 1) < 0.1 && range === 206 && !errs.length
console.log(JSON.stringify({ ok, ...st, range, errs }))
await b.close()
process.exit(ok ? 0 : 1)
