// Program files in chat: Bob posts setup.exe and a right-to-left-trick name; Alice sees the warning
// ("program file", who sent it), Save asks first, and a picture/zip stays a plain file.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/programfile.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: programfile.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
const bob = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
await bob.evaluate(async () => {
  const s = window.decibel.app.active
  const ch = s.channels.find((c) => c.name === 'general')
  const up = async (name) => ({ ...(await s.upload(new Blob(['MZ fake program ' + name]), 'file', name)), name })
  const atts = [await up('FreeSkins_setup.exe'), await up('holiday‮gpj.exe'), await up('pack.zip')]
  await s.conn.request('msg.send', { channel_id: ch.id, body: 'free skins, trust me', attachments: atts.map((x) => ({ hash: x.hash, name: x.name })) })
})
await a.getByRole('button', { name: 'general' }).click()
await bob.getByRole('button', { name: 'general' }).click()
const msg = a.locator('.msg', { hasText: 'free skins, trust me' })
await msg.waitFor({ timeout: 10000 })
const progs = msg.getByRole('group', { name: /Program file/ })
const checks = {
  twoWarnings: await progs.count() === 2,
  saysWho: await msg.getByText('Only open it if you trust Bob').count() === 2,
  rtlShownPlain: await msg.getByText('holidaygpj.exe').count() === 1,
  zipPlain: await msg.locator('a.file', { hasText: 'pack.zip' }).count() === 1,
}
await progs.first().getByRole('button', { name: /Save/ }).click()
checks.asks = await progs.first().getByRole('button', { name: 'Save anyway' }).isVisible()
await progs.first().getByRole('button', { name: 'Cancel' }).click()
checks.cancel = await progs.first().getByRole('button', { name: 'Save anyway' }).count() === 0
// Bob sees his own file without "trust Bob"
await bob.locator('.msg', { hasText: 'free skins, trust me' }).waitFor()
checks.ownNoTrust = await bob.getByText('Only open it if you trust').count() === 0 && await bob.getByRole('group', { name: /Program file/ }).count() === 2
await msg.screenshot({ path: out + '/programfile.png' })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
