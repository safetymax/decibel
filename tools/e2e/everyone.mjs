// @everyone from the owner highlights + counts as a mention for members; a member without the permission only writes plain text.
// Run via tools/e2e/voice.sh <out> tools/e2e/everyone.mjs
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
await a.waitForTimeout(800)
await a.getByRole('button', { name: 'random' }).click()
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
await c.evaluate(async () => { const s = window.decibel.app.active; const g = s.channels.find((x) => x.name === 'general').id; for (let i = 0; i < 45; i++) { for (;;) { try { await s.send(g, `message ${i}\n` + 'line\n'.repeat(i % 4)); break } catch (e) { await new Promise((r) => setTimeout(r, e?.retry_ms ?? 700)) } } } })
await c.getByRole('button', { name: 'random' }).click()
await a.getByRole('button', { name: 'general' }).click()
const box = a.locator('textarea').first()
await box.fill('@ev')
await a.waitForTimeout(300)
const suggested = await a.locator('.mentions', { hasText: '@everyone' }).count()
await box.fill('@everyone game night at 8')
await box.press('Enter')
const got = await c.waitForFunction(() => window.decibel.app.active.mentions.some((m) => m.body.includes('<@everyone>')), null, { timeout: 10000 }).then(() => true, () => false)
await c.getByRole('button', { name: 'general' }).click()
await c.waitForTimeout(800)
const highlighted = await c.locator('.msg.mention').count()
await c.screenshot({ path: out + '/everyone.png' })
// Bob has no permission: his @here stays plain text.
const plain = await c.evaluate(async () => { const s = window.decibel.app.active; const g = s.channels.find((x) => x.name === 'general').id; for (let i = 0; i < 5; i++) { try { const r = await s.conn.request('msg.send', { channel_id: g, body: '<@here> hello' }); return r.message.body } catch (e) { if (!e.retry_ms) return JSON.stringify(e); await new Promise((ok) => setTimeout(ok, e.retry_ms + 100)) } } })
// Channel tags: '#ra' suggests #random, Enter picks it; a typed '#general' is linked too; clicking opens it.
await box.fill('see #ra')
await a.waitForTimeout(300)
const chanSuggest = await a.locator('.mentions[aria-label="Tag a channel"]', { hasText: 'random' }).count()
await box.press('Enter')
await box.type('and #general ')
await box.press('Enter')
const sent = await a.evaluate(() => { const s = window.decibel.app.active; const g = s.channels.find((x) => x.name === 'general').id; return s.messages[g].at(-1).body })
const r = await a.evaluate(() => window.decibel.app.active.channels.find((x) => x.name === 'random').id)
await a.waitForTimeout(500)
await a.locator('.msg button.chan', { hasText: '#random' }).last().click()
const opened = await a.evaluate(() => { const s = window.decibel.app.active; return s.channels.find((x) => x.id === window.decibel.app.activeChannel[s.hostPort])?.name })
const tagsOk = chanSuggest === 1 && /^see <#\d+> and <#\d+>\s*$/.test(sent) && sent.includes(`<#${r}>`) && opened === 'random'
if (!tagsOk) errs.push('channel tags: ' + JSON.stringify({ chanSuggest, sent, opened }))
const ok = suggested === 1 && got && highlighted >= 1 && plain === '@here hello' && !errs.length
console.log(JSON.stringify({ ok, suggested, got, highlighted, plain, errs }))
await b.close()
process.exit(ok ? 0 : 1)
