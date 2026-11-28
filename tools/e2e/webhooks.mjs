// Webhooks: create one in Server settings, post to its URL like an outside tool (Discord JSON),
// the message shows in the channel with the Webhook tag. Run via tools/e2e/voice.sh <out> tools/e2e/webhooks.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await p.evaluate(() => { window.decibel.app.view = 'admin' })
await p.getByRole('button', { name: 'Webhooks', exact: true }).click()
await p.getByPlaceholder('e.g. GitHub').fill('GitHub')
await p.waitForTimeout(400) // the list and channel default load on mount
await p.getByLabel('Channel').selectOption({ label: '#general' })
await p.getByRole('button', { name: 'Create webhook' }).click()
await p.locator('.fresh input').waitFor({ timeout: 10000 })
const url = await p.locator('.fresh input').inputValue()
await p.screenshot({ path: out + '/webhooks-admin.png' })
// An outside tool posts (node fetch, not the page).
const r1 = await fetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ content: 'Build #42 passed', avatar_url: 'https://example.com/x.png' }) })
const r2 = await fetch(url + '?wait=true', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ username: 'CI', embeds: [{ title: 'Release 1.2', description: 'All green', fields: [{ name: 'Tests', value: '412 passed' }] }] }) })
const m2 = await r2.json()
await p.evaluate(() => { window.decibel.app.view = 'chat' })
await p.getByRole('button', { name: 'general' }).click()
await p.waitForTimeout(800)
const tags = await p.locator('.hooktag').count()
const names = await p.locator('.group .author').allInnerTexts()
await p.screenshot({ path: out + '/webhooks-chat.png' })
const res = { url: url.replace(/\/[^/]+$/, '/<token>'), s1: r1.status, s2: r2.status, w2: m2.webhook, tags, names: names.slice(-2), listed: await (async () => { await p.evaluate(() => { window.decibel.app.view = 'admin' }); await p.getByRole('button', { name: 'Webhooks', exact: true }).click(); return p.locator('.items li', { hasText: 'GitHub' }).waitFor({ timeout: 5000 }).then(() => 1, () => 0) })() }
const ok = res.s1 === 204 && res.s2 === 200 && res.w2 === 'CI' && tags === 2 && names.includes('GitHub') && names.includes('CI') && res.listed === 1 && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
