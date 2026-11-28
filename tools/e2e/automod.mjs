// AutoMod: Alice (owner) blocks a word in Server settings > Join & safety; Bob's message with it is
// not posted and shows why (no Retry); a clean message posts; Alice (moderator) isn't filtered.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/automod.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: automod.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
  return p
}
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const bob = await client('Bob', inv)
await a.evaluate(() => { window.decibel.app.view = 'admin' })
await a.getByRole('button', { name: 'Join & safety' }).click()
await a.getByRole('textbox', { name: 'Blocked words' }).fill('scamcoin\nfree nitro')
await a.getByRole('button', { name: 'Save AutoMod' }).click()
const checks = {}
await a.waitForTimeout(800)
// (page.waitForFunction treats an async predicate as always true: evaluate instead.)
checks.saved = await a.evaluate(async () => (await window.decibel.app.active.conn.request('server.config.get')).config.automod.words.join('|')) === 'scamcoin|free nitro'
await a.screenshot({ path: out + '/automod-settings.png', fullPage: true })
await bob.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id) })
const box = bob.getByRole('textbox', { name: /Message #general/ })
await box.fill('buy Scamcoin today')
await box.press('Enter')
checks.blockedShown = await bob.getByText("This message contains a word this server doesn't allow.").waitFor({ timeout: 5000 }).then(() => true, () => false)
checks.noRetry = await bob.locator('.notsent').getByRole('button', { name: 'Retry' }).count() === 0
await bob.screenshot({ path: out + '/automod-blocked.png' })
await box.fill('the scamcoins thread is funny')
await box.press('Enter')
checks.wholeWordsOnly = await bob.locator('main').getByText('the scamcoins thread is funny').waitFor({ timeout: 5000 }).then(() => bob.locator('.msg.failed').getByText('the scamcoins thread is funny').count()).then((n) => n === 0, () => false)
checks.modExempt = await a.evaluate(async () => { const s = window.decibel.app.active; try { await s.conn.request('msg.send', { channel_id: s.channels.find((c) => c.name === 'general').id, body: 'warning: scamcoin is a scam' }); return true } catch { return false } })
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
