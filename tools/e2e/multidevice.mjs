// Multi-device DMs: Alice befriends Bob on her first device, then restores her account on a second
// device. The second device gets her friends from the first (sync), Bob's message reaches both,
// the second device's reply reaches Bob and shows on the first as hers.
// Run via tools/e2e/voice.sh <out> tools/e2e/multidevice.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []; const pages = {}
setTimeout(async () => {
  for (const [n, p] of Object.entries(pages)) console.error(n, JSON.stringify(await p.evaluate(() => window.decibel.app.dm?.log.slice(-15)).catch(() => 'n/a')))
  console.error('WATCHDOG: multidevice.mjs took over 120 s'); process.exit(1)
}, 120000).unref()
async function page(name) {
  const p = await (await b.newContext({ viewport: { width: 1200, height: 800 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  pages[name] = p
  return p
}
async function join(p, name, invite) {
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await ready(p)
}
const ready = (p) => p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready' && window.decibel.app.dm?.ready && window.decibel.app.dm.routes.some((r) => r.requestBox), null, { timeout: 20000 })
  .catch(async (e) => { const st = await p.evaluate(() => ({ st: window.decibel?.app?.active?.status, accounts: window.decibel?.app?.accounts?.length, dm: !!window.decibel?.app?.dm, ready: window.decibel?.app?.dm?.ready, routes: window.decibel?.app?.dm?.routes, log: window.decibel?.app?.dm?.log?.slice(-8), err: window.decibel?.app?.dm?.error, setupErr: window.decibel?.app?.dm?.setupErr, who: window.decibel?.app?.dm?.token })).catch(() => 'n/a'); console.error('not ready:', Object.keys(pages).find((k) => pages[k] === p), JSON.stringify(st)); throw e })
const W = { timeout: 15000 }
// Run something in the page; errors come back as text (thrown objects lose their message otherwise).
const run = async (p, label, fn, arg) => { const r = await p.evaluate(async ([src, a]) => { try { return { v: await (0, eval)(src)(a) } } catch (e) { return { err: String(e?.msg ?? e?.message ?? JSON.stringify(e)) } } }, [fn.toString(), arg]); if (r.err) throw new Error(label + ': ' + r.err); return r.v }
const a1 = await page('alice-pc')
await join(a1, 'Alice', link)
const bob = await page('bob')
await join(bob, 'Bob', await a1.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
const [tA, tB] = [await a1.evaluate(() => window.decibel.app.dm.token), await bob.evaluate(() => window.decibel.app.dm.token)]
await run(a1, 'request', (t) => window.decibel.app.dm.sendRequest(window.decibel.app.active, t), tB)
await bob.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'incoming', tA, W)
await run(bob, 'accept', (t) => window.decibel.app.dm.accept(t), tA)
await a1.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'friend', tB, W)
const res = {}
// Second device: restore Alice's backup.
const backup = await run(a1, 'export', () => window.decibel.app.vault.exportBackup('correct horse battery'))
const a2 = await page('alice-laptop')
await a2.goto(base + '/')
await a2.waitForFunction(() => !!window.decibel?.app?.vault, null, W)
await run(a2, 'import', (t) => window.decibel.app.vault.importBackup(t, 'correct horse battery'), backup)
await a2.reload()
await ready(a2)
res.sameAccount = (await a2.evaluate(() => window.decibel.app.dm.token)) === tA
// The first device notices the new device and syncs it.
await run(a1, 'refresh', () => window.decibel.app.dm.refreshDevices())
res.synced = await a2.waitForFunction((t) => window.decibel.app.dm.friends[t]?.state === 'friend', tB, W).then(() => true, () => false)
res.devicesOnA1 = await a1.evaluate(() => window.decibel.app.dm.myCard?.devices?.length)
// Bob learns Alice's second device (devices message) and writes: both of Alice's devices get it.
await bob.waitForFunction((t) => (window.decibel.app.dm.friends[t]?.card?.devices?.length ?? 1) === 2, tA, W).catch(() => {})
await bob.evaluate((t) => window.decibel.app.dm.send(t, 'hi both'), tA)
const got = (p, t, text) => p.waitForFunction(([t, x]) => (window.decibel.app.dm.messages[t] ?? []).some((m) => m.text === x), [t, text], W).then(() => true, () => false)
res.bobToBoth = [await got(a1, tB, 'hi both'), await got(a2, tB, 'hi both')]
// Alice answers from the laptop: Bob gets it, and her PC shows it as hers.
await a2.evaluate((t) => window.decibel.app.dm.send(t, 'from my laptop'), tB)
res.laptopToBob = await got(bob, tA, 'from my laptop')
res.pcSeesIt = await a1.waitForFunction((t) => (window.decibel.app.dm.messages[t] ?? []).some((m) => m.text === 'from my laptop' && m.from === window.decibel.app.dm.token), tB, W).then(() => true, () => false)
await a2.screenshot({ path: out + '/multidevice-laptop.png' })
// Settings > Accounts lists both devices; the PC removes the laptop, which notices.
await a1.evaluate(() => window.decibel.app.openSettings('accounts'))
res.listed = await a1.getByTestId('devices').locator('li').count()
await a1.screenshot({ path: out + '/multidevice-devices.png' })
const lapId = await a2.evaluate(() => window.decibel.app.dm.debug().device)
await run(a1, 'remove', (id) => window.decibel.app.dm.removeDevice(id), lapId)
await run(a2, 'refresh2', () => window.decibel.app.dm.refreshDevices())
res.laptopRemoved = await a2.waitForFunction(() => window.decibel.app.dm.removed, null, W).then(() => true, () => false)
const ok = res.sameAccount && res.synced && res.devicesOnA1 === 2 && res.bobToBoth.every(Boolean) && res.laptopToBob && res.pcSeesIt && res.listed === 2 && res.laptopRemoved && !errs.length
console.log(JSON.stringify({ ok, ...res, errs, logs: ok ? undefined : { a1: await a1.evaluate(() => window.decibel.app.dm.log.slice(-10)), a2: await a2.evaluate(() => window.decibel.app.dm.log.slice(-10)) } }))
await b.close()
process.exit(ok ? 0 : 1)
