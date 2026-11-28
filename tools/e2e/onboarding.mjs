// Welcome questions: Alice (owner) sets them up in Server settings > Welcome (one question, an answer
// that gives the 'minecraft' role); Bob joins, gets the welcome dialog by himself, picks Minecraft and
// gets the role; the server menu reopens it with his pick. Run via: tools/e2e/voice.sh <out> tools/e2e/onboarding.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: onboarding.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch()
const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  console.error('client', name); await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
  return p
}
const checks = {}
const fail = async (what, p) => { await p.screenshot({ path: out + '/onboarding-fail.png' }); console.error('FAIL at', what, JSON.stringify(checks), errs); process.exit(1) }
const a = await client('Alice', link)
await a.evaluate(async () => { await window.decibel.app.active.conn.request('role.create', { name: 'minecraft', position: 2, perms: '1' }); await window.decibel.app.active.conn.request('role.create', { name: 'mods', position: 3, perms: String(1 << 5) }) })
// set it up through the editor
await a.evaluate(() => { window.decibel.app.view = 'admin' })
await a.locator('.admin nav').getByRole('button', { name: 'Welcome' }).click()
await a.getByRole('button', { name: 'Add question' }).click()
await a.getByLabel('Question 1').fill('Which games do you play?')
await a.getByLabel('Answer 1').fill('Minecraft')
const roleOpts = await a.getByLabel('Role for this answer').locator('option').allTextContents()
checks.onlySafeRoles = roleOpts.includes('Gives minecraft') && !roleOpts.some((o) => o.includes('mods'))
await a.getByLabel('Role for this answer').selectOption({ label: 'Gives minecraft' })
await a.getByRole('button', { name: 'Add answer' }).click()
await a.getByLabel('Answer 2').fill('Valheim')
await a.getByText('Ask new members these questions').click()
await a.getByRole('button', { name: 'Save' }).click()
await a.getByText('Saved').waitFor({ timeout: 5000 }).catch(() => fail('save', a))
await a.locator('.content').screenshot({ path: out + '/onboarding-admin.png' })
// Bob joins and is welcomed
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const bob = await client('Bob', inv)
const dlg = bob.getByRole('dialog', { name: /Welcome to/ })
await dlg.waitFor({ timeout: 8000 }).catch(() => fail('welcome dialog', bob))
await dlg.getByRole('button', { name: /Minecraft/ }).click()
await dlg.screenshot({ path: out + '/onboarding-welcome.png' })
await dlg.getByRole('button', { name: 'Done' }).click()
await dlg.waitFor({ state: 'hidden', timeout: 5000 }).catch(() => fail('dialog closes', bob))
checks.gotRole = await bob.waitForFunction(() => { const s = window.decibel.app.active; const r = s.roles.find((r) => r.name === 'minecraft'); return r && s.you.roles?.includes(r.id) }, null, { timeout: 5000 }).then(() => true, () => false)
// reopen from the server menu: the pick is remembered
await bob.locator('.server-head, button:has(.name)').first().click()
await bob.getByRole('menuitem', { name: 'Welcome questions' }).click()
checks.remembered = await bob.getByRole('dialog', { name: /Welcome to/ }).getByRole('button', { name: /Minecraft/ }).getAttribute('aria-pressed') === 'true'
// a reload does not ask again
await bob.reload()
await bob.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
await bob.waitForTimeout(1200)
checks.notAgain = (await bob.getByRole('dialog', { name: /Welcome to/ }).count()) === 0
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
