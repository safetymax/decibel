// Status + notification levels: Alice sets "Do not disturb" (Bob sees it, Alice gets no pop-ups),
// then "Online" with #random on "All messages" (pop-up for a plain message there) and #general on
// "Nothing" (no pop-up even for a mention). Pop-ups are counted through a stub Notification API.
// Then Settings > Notifications: the test button pops up + plays the soft sound (oscillators counted
// through a stub AudioContext), Sound off = no sound, a refused pop-up shows its error.
// Run via tools/e2e/voice.sh <out> tools/e2e/notify.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const ctx = await b.newContext({ viewport: { width: 1300, height: 820 } })
  await ctx.addInitScript(() => {
    window.__n = []
    window.__osc = 0
    const AC = window.AudioContext
    window.AudioContext = class extends AC { createOscillator() { window.__osc++; return super.createOscillator() } }
    window.Notification = class { constructor(t, o) { if (window.__fail) throw new Error('blocked by the test'); window.__n.push(t + ' | ' + (o?.body ?? '')) } static permission = 'granted'; static requestPermission() { return Promise.resolve('granted') } close() {} }
    // Pop-ups only fire when the window isn't focused.
    Document.prototype.hasFocus = () => false
  })
  const p = await ctx.newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
await a.evaluate(() => window.decibel.app.set('notifications', true))
const c = await client('Bob', await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link))
const tA = await a.evaluate(() => window.decibel.app.active.token)
const say = (p, ch, body) => p.evaluate(async ([ch, body]) => { const s = window.decibel.app.active; const id = s.channels.find((x) => x.name === ch).id
  for (let i = 0; i < 8; i++) { try { await s.send(id, body); return } catch (e) { await new Promise((r) => setTimeout(r, (e?.retry_ms ?? 800) + 100)) } } }, [ch, body])
await a.getByRole('button', { name: 'announcements' }).click()
// 1. Do not disturb via the status menu.
await a.getByRole('button', { name: /^Status:/ }).click()
await a.getByRole('menuitemradio', { name: /Do not disturb/ }).click()
const bobSees = await c.waitForFunction((t) => window.decibel.app.active.statuses[t] === 'dnd', tA, { timeout: 8000 }).then(() => true, () => false)
await c.waitForTimeout(300)
await c.screenshot({ path: out + '/notify-dnd.png' })
await say(c, 'general', `<@${tA}> are you there?`)
await a.waitForTimeout(1500)
const dndPopups = await a.evaluate(() => window.__n.length)
// 2. Online again; #random = All messages (bell menu), #general = Nothing.
await a.evaluate(() => window.decibel.app.setStatus(''))
await a.getByRole('button', { name: 'random' }).click()
await a.getByRole('button', { name: /Notifications for this channel/ }).click()
await a.getByRole('menuitemradio', { name: /All messages/ }).click()
await a.getByRole('button', { name: 'general' }).click()
await a.getByRole('button', { name: /Notifications for this channel/ }).click()
await a.getByRole('menuitemradio', { name: /Nothing/ }).click()
await a.getByRole('button', { name: 'announcements' }).click()
await say(c, 'random', 'anyone up for a round?')
await say(c, 'general', `<@${tA}> mention in a muted channel`)
await a.waitForTimeout(1500)
const popups = await a.evaluate(() => window.__n)
const soundWithPopup = await a.evaluate(() => window.__osc)
// 3. Settings > Notifications: test button, sound toggle, error text.
await a.evaluate(() => { window.__n = []; window.__osc = 0 })
await a.evaluate(() => window.decibel.app.openSettings?.('notifications'))
await a.getByTestId('notify-test').waitFor({ timeout: 8000 })
await a.getByTestId('notify-test').click()
await a.getByTestId('notify-test-result').waitFor({ timeout: 4000 })
const test1 = await a.evaluate(() => ({ n: window.__n.length, osc: window.__osc }))
await a.getByRole('switch', { name: 'Notification sound' }).click()
await a.getByTestId('notify-test').click()
await a.waitForTimeout(300)
const test2 = await a.evaluate(() => ({ n: window.__n.length, osc: window.__osc }))
await a.evaluate(() => { window.__fail = true })
await a.getByTestId('notify-test').click()
const errText = await a.getByTestId('notify-error').innerText({ timeout: 4000 }).catch(() => '')
await a.screenshot({ path: out + '/notify-settings.png' })
const settingsOk = test1.n === 1 && test1.osc === 2 && test2.n === 2 && test2.osc === 2 && errText.includes('blocked by the test')
const ok = bobSees && dndPopups === 0 && popups.length === 1 && popups[0].includes('anyone up for a round?') && soundWithPopup === 2 && settingsOk && !errs.length
console.log(JSON.stringify({ ok, bobSees, dndPopups, popups, soundWithPopup, test1, test2, errText, errs }))
await b.close()
process.exit(ok ? 0 : 1)
