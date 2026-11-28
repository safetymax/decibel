// Quality of life: "New messages" divider, Ctrl+K quick switcher, Alt+Down, drafts per channel.
// Run via tools/e2e/voice.sh <out> tools/e2e/qol.mjs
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
await c.evaluate(async () => { const s = window.decibel.app.active; const g = s.channels.find((x) => x.name === 'general').id; for (const t of ['one new', 'two new', 'three new']) await s.send(g, t) })
await a.waitForTimeout(1200)
// Ctrl+K -> "gen" -> Enter opens #general with the divider.
await a.keyboard.press('Control+k')
await a.keyboard.type('gen')
await a.keyboard.press('Enter')
await a.waitForTimeout(1000)
const at = await a.evaluate(() => { const s = window.decibel.app.active; return s.channels.find((x) => x.id === window.decibel.app.activeChannel[s.hostPort])?.name })
const divider = await a.locator('.newdiv').count()
await a.screenshot({ path: out + '/qol-divider.png' })
// Draft survives a channel switch.
const box = a.locator('textarea').first()
await box.fill('half-written thought')
await a.keyboard.press('Alt+ArrowDown')
await a.waitForTimeout(400)
const moved = await a.evaluate(() => { const s = window.decibel.app.active; return s.channels.find((x) => x.id === window.decibel.app.activeChannel[s.hostPort])?.name })
const otherText = await a.locator('textarea').first().inputValue()
await a.keyboard.press('Alt+ArrowUp')
await a.waitForTimeout(400)
const back = await a.locator('textarea').first().inputValue()
const res = { at, divider, moved, otherText, back }
const ok = at === 'general' && divider === 1 && moved && moved !== 'general' && otherText === '' && back === 'half-written thought' && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
