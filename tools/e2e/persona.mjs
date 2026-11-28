// Personas were removed: an old persona membership moves to the main identity on the next start,
// keeps its messages and roles, and its profile is signed again. Run via tools/e2e/voice.sh <out> tools/e2e/persona.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite, persona = false) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  if (persona) await p.evaluate(() => { globalThis.__decibelTestPersona = true })
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv, true)
const before = await c.evaluate(async () => {
  const app = window.decibel.app, s = app.active
  await s.publishProfile({ name: 'Bobby', accent: '#9db7d5' })
  const g = s.channels.find((x) => x.name === 'general').id
  await s.send(g, 'sent as a persona')
  return { token: s.token, mode: app.vault.active.servers[0].mode }
})
await c.reload()
await c.waitForFunction((old) => { const s = window.decibel?.app?.active; return s?.status === 'ready' && s.token !== old && window.decibel.app.vault.active.servers[0].mode === 'main' }, before.token, { timeout: 30000 }).catch(() => {})
await c.waitForTimeout(1500)
const after = await c.evaluate(async () => {
  const app = window.decibel.app, s = app.active
  const g = s.channels.find((x) => x.name === 'general').id
  const h = await s.conn.request('msg.history', { channel_id: g })
  return { token: s.token, mode: app.vault.active.servers[0].mode, name: s.profiles[s.token]?.name, mine: h.messages.filter((m) => m.body === 'sent as a persona').map((m) => m.author), reach: app.dm?.reachability().map((r) => r.state) }
})
const ok = before.mode === 'persona' && after.mode === 'main' && after.token !== before.token && after.name === 'Bobby' && after.mine.length === 1 && after.mine[0] === after.token && !errs.length
console.log(JSON.stringify({ ok, before, after, errs }))
await b.close()
process.exit(ok ? 0 : 1)
