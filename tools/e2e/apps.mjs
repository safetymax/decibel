// App channels: the Dev News app in a sealed frame. Owner creates the channel, a member files a bug report
// through the page, the owner sees it live; the page cannot reach the client. Run via tools/e2e/voice.sh <out> tools/e2e/apps.mjs
import { chromium } from 'playwright'
import { cpSync, mkdirSync } from 'node:fs'
mkdirSync('../data/vtest/apps', { recursive: true })
cpSync('../apps/devnews', '../data/vtest/apps/devnews', { recursive: true })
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
const chId = await a.evaluate(async () => (await window.decibel.app.active.conn.request('channel.create', { kind: 'app', name: 'dev-news', app: 'devnews' })).channel.id)
await a.waitForTimeout(500)
await a.getByRole('button', { name: 'dev-news' }).click()
const fa = a.frameLocator('iframe.frame')
await fa.locator('#ver').filter({ hasText: /Decibel \d|News unavailable/ }).waitFor({ timeout: 30000 })
const ver = await fa.locator('#ver').textContent()
await a.screenshot({ path: out + '/apps-owner.png' })
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
await c.getByRole('button', { name: 'dev-news' }).click()
const fc = c.frameLocator('iframe.frame')
await fc.locator('form[data-coll=bugs] input[name=title]').fill('Voice cuts out')
await fc.locator('form[data-coll=bugs] textarea').fill('After 10 minutes in Lounge')
await fc.getByRole('button', { name: 'Send report' }).click()
const seen = await fa.locator('#list-bugs .item', { hasText: 'Voice cuts out' }).waitFor({ timeout: 10000 }).then(() => true, () => false)
const who = await fa.locator('#list-bugs .item b').first().textContent().catch(() => '')
// Sealed: the page can't read the client or reach the network.
const sealed = await c.frames().find((f) => f.url().includes('/apps/devnews'))?.evaluate(async () => {
  let parentBlocked = false, netBlocked = false, storage = false
  try { parent.document.title } catch { parentBlocked = true }
  try { await fetch('https://example.com'); } catch { netBlocked = true }
  try { localStorage.length; storage = true } catch { }
  return { parentBlocked, netBlocked, storage }
})
await c.screenshot({ path: out + '/apps-member.png' })
// Bridge handshake: the SDK learns what this client can do; unknown calls fail clearly.
const hs = await c.frames().find((f) => f.url().includes('/apps/devnews'))?.evaluate(async () => {
  const h = await window.decibel.ready
  let err = null
  try { await new Promise((ok, no) => { const id = 999; addEventListener('message', (e) => { if (e.data?.id === id) (e.data.ok ? ok : no)(e.data.error) }); parent.postMessage({ decibel: 1, id, call: 'teleport' }, '*') }) } catch (e) { err = e?.code }
  return { bridge: h.bridge, add: window.decibel.supports('add'), teleport: window.decibel.supports('teleport'), err }
})
if (!(hs?.bridge === 3 && hs.add && !hs.teleport && hs.err === 'unsupported')) errs.push('handshake: ' + JSON.stringify(hs))
// A channel kind from a newer server shows up and explains itself instead of disappearing.
await c.evaluate(() => { const s = window.decibel.app.active; s.channels = [...s.channels, { id: 9999, kind: 'gallery', name: 'future-gallery', topic: '', parent_id: null, position: 99, slowmode_sec: 0 }] })
await c.getByRole('button', { name: 'future-gallery' }).click()
const needs = await c.getByText('This channel needs a newer Decibel').count()
if (needs !== 1) errs.push('unknown kind not explained')
await c.screenshot({ path: out + '/apps-newer.png' })
const ok = /Decibel \d/.test(ver) && seen && who === 'Bob' && sealed?.parentBlocked && sealed?.netBlocked && !sealed?.storage && !errs.length
console.log(JSON.stringify({ ok, ver, seen, who, sealed, errs }))
await b.close()
process.exit(ok ? 0 : 1)
