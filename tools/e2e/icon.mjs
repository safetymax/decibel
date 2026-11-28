// Server icon: the owner picks a picture in Server settings > Overview (crop dialog), saves, and
// every member's server list shows it (also after a reload while offline-cached). Run via tools/e2e/voice.sh <out> tools/e2e/icon.mjs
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
const a = await client('Owner', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Member', inv)
await a.evaluate(() => { window.decibel.app.view = 'admin' })
await a.waitForTimeout(800)
const png = Buffer.from((await a.evaluate(() => { const c = document.createElement('canvas'); c.width = 300; c.height = 200; const x = c.getContext('2d'); x.fillStyle = '#2a9d8f'; x.fillRect(0, 0, 300, 200); x.fillStyle = '#f3d67a'; x.beginPath(); x.arc(150, 100, 60, 0, 7); x.fill(); return c.toDataURL('image/png') })).split(',')[1], 'base64')
await a.locator('.iconrow input[type=file]').setInputFiles({ name: 'icon.png', mimeType: 'image/png', buffer: png })
await a.getByRole('dialog', { name: 'Fit the server icon' }).getByRole('button', { name: 'Apply' }).click()
await a.waitForFunction(() => !!document.querySelector('.iconrow img.sico'), null, { timeout: 10000 }).catch(() => errs.push('no preview'))
await a.getByRole('button', { name: 'Save all' }).click()
await a.waitForTimeout(800)
await a.screenshot({ path: out + '/icon-admin.png' })
const memberRail = await c.waitForFunction(() => !!document.querySelector('.rail img.sico'), null, { timeout: 10000 }).then(() => true, () => false)
await c.screenshot({ path: out + '/icon-member.png' })
await c.reload()
const cached = await c.waitForFunction(() => !!document.querySelector('.rail img.sico'), null, { timeout: 10000 }).then(() => true, () => false)
const ok = memberRail && cached && !errs.length
console.log(JSON.stringify({ ok, memberRail, cached, errs }))
await b.close()
process.exit(ok ? 0 : 1)
