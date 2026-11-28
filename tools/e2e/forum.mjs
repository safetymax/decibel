// Forum channels: the owner creates one in the channel dialog; Bob posts (title + details) and Alice replies
// in the post's thread; the post card shows the reply count; newest activity sorts first; finding posts works.
// Run via tools/e2e/voice.sh <out> tools/e2e/forum.mjs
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
const c = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
const step = (name, ok, d) => { if (!ok) errs.push(name + (d !== undefined ? ': ' + JSON.stringify(d) : '')) }
// Owner: server menu > Create channel > Forum.
await a.locator('aside.side button.head').click()
await a.getByRole('menuitem', { name: 'Create channel' }).click()
const dlg = a.getByRole('dialog', { name: 'Create channel' })
await dlg.getByRole('radio', { name: /Forum/ }).click()
await dlg.locator('input').first().fill('Ideas')
await dlg.getByRole('button', { name: /^Create/ }).click()
step('forum created + opened', await a.locator('header.top h1', { hasText: 'ideas' }).waitFor({ timeout: 10000 }).then(() => true, () => false))
// Bob: two posts.
await c.getByRole('button', { name: 'ideas' }).click()
for (const [t, d] of [['Soundboard', 'Short clips for raids, opt-in'], ['Dark map theme', '']]) {
  await c.getByRole('button', { name: 'New post' }).click()
  await c.getByLabel('Post title').fill(t)
  if (d) await c.getByLabel('Post text').fill(d)
  await c.getByRole('button', { name: 'Post', exact: true }).click()
  await c.waitForTimeout(1200) // new members have a send rate limit
}
const cards = () => a.locator('.post .ttl').allTextContents()
await a.waitForFunction(() => document.querySelectorAll('.post').length === 2, null, { timeout: 10000 })
step('newest post first', (await cards())[0] === 'Dark map theme', await cards())
// Alice replies to the older post: it moves to the top and shows 1 reply.
await a.locator('.post', { hasText: 'Soundboard' }).click()
await a.getByPlaceholder('Reply in the thread').fill('yes, with a volume cap')
await a.getByPlaceholder('Reply in the thread').press('Enter')
step('reply count on the card', await c.locator('.post', { hasText: 'Soundboard' }).locator('.rep', { hasText: '1' }).waitFor({ timeout: 10000 }).then(() => true, () => false))
await c.waitForTimeout(300)
step('activity moves it up', (await c.locator('.post .ttl').allTextContents())[0] === 'Soundboard', await c.locator('.post .ttl').allTextContents())
step('reply is not a post', (await c.locator('.post').count()) === 2)
await c.getByLabel('Find a post').fill('map')
step('find', (await c.locator('.post').count()) === 1)
await c.getByLabel('Find a post').fill('')
await c.locator('.post', { hasText: 'Soundboard' }).click()
step('thread opens from the card', await c.locator('aside.thread .msg', { hasText: 'volume cap' }).waitFor({ timeout: 10000 }).then(() => true, () => false))
await c.screenshot({ path: out + '/forum.png' })
const ok = !errs.length
console.log(JSON.stringify({ ok, errs }))
await b.close()
process.exit(ok ? 0 : 1)
