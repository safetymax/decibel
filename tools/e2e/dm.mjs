// Friends + E2EE DMs end to end: Alice sends Bob a friend request from his member card, Bob accepts,
// they exchange messages through the volunteer mailboxes (courier connections). Headless, no GUI.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/dm.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 } })
  const p = await ctx.newPage()
  p.on('console', (m) => m.type() === 'error' && !m.text().includes('status of 404') && errs.push(name + ': ' + m.text())) // 404: the deliberate check that a freed blob is gone
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  await p.waitForFunction(() => window.decibel.app.dm?.ready && window.decibel.app.dm.routes.length > 0, null, { timeout: 20000 })
  return p
}
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
await c.waitForTimeout(1000) // Bob's request box + keys are up
// Alice: open Bob's card from the member list, Add friend.
await a.getByRole('button', { name: 'general' }).click()
await a.locator('aside').getByText('Bob', { exact: true }).first().click()
await a.getByRole('button', { name: 'Add friend' }).click()
await a.waitForTimeout(1500)
await a.screenshot({ path: out + '/dm-1-card.png' })
// Bob: Home > Friends > Requests > Accept.
await c.getByRole('button', { name: 'Home' }).click()
await c.locator('nav button.nv', { hasText: /Friends/ }).first().click()
await c.getByRole('tab', { name: /Requests/ }).click()
await c.waitForTimeout(500)
await c.screenshot({ path: out + '/dm-2-request.png' })
await c.getByRole('button', { name: 'Accept' }).click()
await a.waitForFunction(() => Object.values(window.decibel.app.dm.friends).some((f) => f.state === 'friend'), null, { timeout: 15000 })
// Alice messages Bob from Home.
await a.mouse.click(5, 400)
await a.getByRole('button', { name: 'Home' }).click()
await a.locator('.dmr', { hasText: 'Bob' }).click()
const box = a.getByPlaceholder('Message Bob')
await box.fill('hey Bob, this is end-to-end encrypted https://example.com')
await box.press('Enter')
await c.waitForFunction(() => Object.values(window.decibel.app.dm.messages).flat().some((m) => m.text.startsWith('hey Bob')), null, { timeout: 15000 })
await c.locator('.dmr', { hasText: 'Alice' }).click()
const box2 = c.getByPlaceholder('Message Alice')
await box2.fill('works! the server only saw a sealed box')
await box2.press('Enter')
await a.waitForFunction(() => Object.values(window.decibel.app.dm.messages).flat().some((m) => m.text.startsWith('works!')), null, { timeout: 15000 })
await a.waitForTimeout(800)
await a.screenshot({ path: out + '/dm-3-alice.png' })
await c.screenshot({ path: out + '/dm-4-bob.png' })
// Encrypted attachment: Alice attaches a PNG through the file picker, Bob gets it decrypted, the blob is freed.
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAHElEQVR42mP8z8Dwn4EIwDiqkL4KGRkZiVYIAKjFBgn3nVJZAAAAAElFTkSuQmCC', 'base64')
await a.locator('input[type=file]').setInputFiles({ name: 'tiny.png', mimeType: 'image/png', buffer: png })
await a.getByPlaceholder('Message Bob').fill('a picture')
await a.getByPlaceholder('Message Bob').press('Enter')
await c.waitForFunction(() => Object.values(window.decibel.app.dm.messages).flat().some((m) => m.att?.[0]?.state === 'ready'), null, { timeout: 20000 })
const got = await c.evaluate(async () => {
  const dm = window.decibel.app.dm
  const m = Object.values(dm.messages).flat().find((x) => x.att?.length)
  const f = await dm.fileBytes(m.att[0].sha)
  const s = window.decibel.app.servers.find((x) => x.hostPort === m.att[0].blob.host)
  const res = await fetch(`${s.baseUrl()}/api/mailbox/blob/${m.att[0].blob.id}`, { headers: { Authorization: 'Bearer ' + s.conn.sessionToken } })
  return { len: f?.bytes.length, text: m.text, name: m.att[0].name, afterDelete: res.status }
})
if (got.len !== png.length || got.text !== 'a picture' || got.name !== 'tiny.png') errs.push('attachment: ' + JSON.stringify(got))
for (let i = 0; i < 20 && got.afterDelete !== 404; i++) {
  await c.waitForTimeout(250)
  got.afterDelete = await c.evaluate(async () => { const m = Object.values(window.decibel.app.dm.messages).flat().find((x) => x.att?.length); const s = window.decibel.app.servers.find((x) => x.hostPort === m.att[0].blob.host); return (await fetch(`${s.baseUrl()}/api/mailbox/blob/${m.att[0].blob.id}`, { headers: { Authorization: 'Bearer ' + s.conn.sessionToken } })).status })
}
if (got.afterDelete !== 404) errs.push('attachment blob not freed: ' + got.afterDelete)
await c.waitForTimeout(500)
await c.screenshot({ path: out + '/dm-5-attachment.png' })

// Edit, delete and reply: Alice edits and deletes her own messages, Bob's view follows.
const ids = await a.evaluate(async () => {
  const dm = window.decibel.app.dm
  const bob = Object.values(dm.friends)[0].account
  await dm.send(bob, 'typo mesage')
  await dm.send(bob, 'to be deleted')
  const mine = dm.messages[bob].filter((m) => m.from === dm.token)
  const [t, d] = mine.slice(-2)
  await dm.editMessage(bob, t.id, 'typo message (fixed)')
  await dm.deleteMessage(bob, d.id)
  await dm.send(bob, 'replying', t.id)
  return { t: t.id, d: d.id }
})
const view = await c.waitForFunction((ids) => {
  const list = Object.values(window.decibel.app.dm.messages).flat()
  const t = list.find((m) => m.id === ids.t), d = list.find((m) => m.id === ids.d), r = list.find((m) => m.text === 'replying')
  return t?.text === 'typo message (fixed)' && t.edited && !d && r?.reply_to === ids.t ? true : false
}, ids, { timeout: 20000 }).then(() => true, () => false)
if (!view) errs.push('edit/delete/reply did not arrive: ' + JSON.stringify(await c.evaluate(() => Object.values(window.decibel.app.dm.messages).flat().slice(-4).map((m) => [m.text, m.edited, m.reply_to]))))
await c.waitForTimeout(400)
await c.screenshot({ path: out + '/dm-6-edit-reply.png' })

// Safety numbers match on both sides; verifying sticks.
const sa = await a.evaluate(() => { const dm = window.decibel.app.dm; return dm.safety(Object.keys(dm.friends)[0]) })
const sb = await c.evaluate(() => { const dm = window.decibel.app.dm; return dm.safety(Object.keys(dm.friends)[0]) })
if (!sa || sa !== sb) errs.push('safety numbers differ: ' + sa + ' / ' + sb)
const ver = await a.evaluate(async () => { const dm = window.decibel.app.dm; const t = Object.keys(dm.friends)[0]; await dm.setVerified(t, true); return dm.isVerified(t) })
if (!ver) errs.push('verify did not stick')

// Reactions (UI on Bob's side), Markdown, and Alice's profile picture travelling inside the DM.
await a.evaluate(async () => { const dm = window.decibel.app.dm; await dm.send(Object.keys(dm.friends)[0], 'this is **bold**') })
await c.waitForFunction(() => document.querySelector('.scroll .msg strong')?.textContent === 'bold', null, { timeout: 15000 }).catch(() => errs.push('markdown not rendered in DMs'))
const last = c.locator('.scroll .msg', { hasText: 'this is' }).last()
await last.hover()
await c.waitForTimeout(300)
await last.getByRole('button', { name: 'Add reaction' }).click()
await c.waitForTimeout(300)
await c.locator('.picker button[data-e]').first().click()
await a.waitForFunction(() => Object.values(window.decibel.app.dm.messages).flat().some((m) => m.text === 'this is **bold**' && m.reactions && Object.values(m.reactions).some((w) => w.length === 1)), null, { timeout: 15000 })
  .catch(() => errs.push('reaction did not arrive'))
const pic = await a.evaluate(async (b64) => {
  const app = window.decibel.app
  const bytes = Uint8Array.from(atob(b64), (ch) => ch.charCodeAt(0))
  const hash = await app.myProfile.addImage(new Blob([bytes], { type: 'image/png' }))
  app.myProfile.main = { ...(app.myProfile.main ?? { name: 'Alice', accent: '#ff8f7e' }), avatar: hash }
  await app.dm.shareProfiles()
  return hash
}, png.toString('base64'))
await c.waitForFunction(() => Object.values(window.decibel.app.dm.friends).some((f) => f.profile?.avatar?.state === 'ready'), null, { timeout: 20000 })
  .catch(() => errs.push('profile picture did not arrive'))
await c.waitForTimeout(500)
const pics = await c.locator('.scroll .msg .av img.pic').count()
if (!pics) errs.push('DM view shows no profile picture')
await c.screenshot({ path: out + '/dm-7-react-profile.png' })

// "?" explainer next to the encryption badge opens a plain explanation.
await c.getByRole('button', { name: /What is this\? End-to-end/ }).click()
const expl = await c.getByRole('dialog', { name: 'End-to-end encrypted messages' }).textContent().catch(() => '')
if (!/can.t read them/.test(expl)) errs.push('explainer: ' + expl)
await c.screenshot({ path: out + '/dm-8-explain.png' })
await c.keyboard.press('Escape')

// After a reload Alice's Olm state comes back from IndexedDB and the conversation continues.
await a.reload()
await a.waitForFunction(() => window.decibel?.app?.dm?.ready && window.decibel.app.active?.status === 'ready', null, { timeout: 30000 })
await a.evaluate(async () => { const dm = window.decibel.app.dm; const bob = Object.values(dm.friends)[0]; await dm.send(bob.account, 'after reload') })
await c.waitForFunction(() => Object.values(window.decibel.app.dm.messages).flat().some((m) => m.text === 'after reload'), null, { timeout: 15000 })
const st = await a.evaluate(() => JSON.parse(JSON.stringify(window.decibel.app.dm.debug())))
console.log(JSON.stringify({ alice: st, errors: errs }))
await b.close()
process.exit(errs.length ? 1 : 0)
