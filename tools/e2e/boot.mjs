// Slow start-up explains itself: with a desktop bridge whose keychain call never answers, the boot
// screen says after 5 s what it waits for (2026-11-25: Max's Linux app hung on the loading screen).
// Run via tools/e2e/voice.sh <out> tools/e2e/boot.mjs
import { chromium } from 'playwright'
const [, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const ctx = await b.newContext()
await ctx.addInitScript(() => {
  class Channel { onmessage = null }
  window.__TAURI__ = { core: { Channel, invoke: (c) => c === 'vault_load' ? new Promise(() => {}) : Promise.resolve(null) },
    event: { listen: async () => () => {} }, window: { getCurrentWindow: () => new Proxy({}, { get: () => async () => () => {} }) } }
})
const p = await ctx.newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/')
await p.waitForTimeout(1500)
const early = await p.locator('.boot .why').count()
const msg = await p.locator('.boot .why').innerText({ timeout: 8000 }).catch(() => '')
await p.screenshot({ path: out + '/boot-slow.png' })
const ok = early === 0 && msg.includes('keychain') && !errs.length
console.log(JSON.stringify({ ok, early, msg, errs }))
await b.close()
process.exit(ok ? 0 : 1)
