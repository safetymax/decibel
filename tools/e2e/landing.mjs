// Invite landing page: an invite opened in a normal browser explains Decibel, offers the download and the
// "Open in Decibel" deep link; a used-up invite says so. Run via tools/e2e/voice.sh <out> tools/e2e/landing.mjs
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
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const code = new URL(inv.replace('decibel:', 'http:')).searchParams.get('i')
const page = await (await b.newContext({ viewport: { width: 420, height: 860 }, userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)' })).newPage()
page.on('pageerror', (e) => errs.push('landing: ' + e))
await page.goto('http://127.0.0.1:7711/join/' + code)
const open = await page.getByRole('link', { name: 'Open in Decibel' }).getAttribute('href')
const os = await page.locator('#os').textContent()
await page.screenshot({ path: out + '/landing.png', fullPage: true })
await page.goto('http://127.0.0.1:7711/join/doesnotexist')
const dead = await page.getByText('expired or was used up').count()
const ok = open === inv && /setup\.exe/.test(os) && dead === 1 && !errs.length
console.log(JSON.stringify({ ok, open, os, dead, errs }))
await b.close()
process.exit(ok ? 0 : 1)
