// Wiki channels: Alice creates a wiki channel and a page with headings/lists; Bob sees it live;
// both edit at once -> Bob gets the conflict notice and keeps his text; history shows versions and
// restores the first. Run via: tools/e2e/voice.sh <out> tools/e2e/wiki.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: wiki.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
  return p
}
const checks = {}
const fail = async (what, p) => { await p.screenshot({ path: out + '/wiki-fail.png' }); console.error('FAIL at', what, JSON.stringify(checks), errs); process.exit(1) }
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const bob = await client('Bob', inv)
// Alice makes the channel through the dialog
await a.locator('button:has(.name)').first().click()
await a.getByRole('menuitem', { name: 'Create channel' }).click()
await a.getByRole('radio', { name: /Wiki/ }).click()
await a.getByRole('dialog', { name: 'Create channel' }).getByLabel('Name').fill('guide')
await a.getByRole('dialog', { name: 'Create channel' }).getByRole('button', { name: 'Create', exact: true }).click()
await a.getByTestId('wiki-page').waitFor({ timeout: 5000 }).catch(() => fail('wiki view', a))
await a.getByRole('button', { name: 'New page' }).click()
await a.getByLabel('Page title').fill('Server guide')
await a.getByLabel('Page text').fill('# Welcome\nBe **nice**.\n\n## Games\n- Minecraft\n- Valheim\n\n## Rules\n1. No spam\n2. Have fun')
await a.getByRole('button', { name: 'Create page' }).click()
await a.locator('.md h4', { hasText: 'Games' }).waitFor({ timeout: 5000 }).catch(() => fail('rendered', a))
checks.rendered = (await a.locator('.md ul li').count()) === 2 && (await a.locator('.md ol li').count()) === 2
checks.toc = (await a.locator('.toc button').count()) === 3
await a.locator('.wiki').screenshot({ path: out + '/wiki-page.png' })
// Bob opens it
await bob.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'guide').id) })
checks.bobSees = await bob.locator('.head h2', { hasText: 'Server guide' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
// both start editing version 1; Alice saves first
await a.getByRole('button', { name: 'Edit' }).click(); await bob.getByRole('button', { name: 'Edit' }).click()
await a.getByLabel('Page text').fill('# Welcome\nAlice was here.')
await a.getByRole('button', { name: 'Save' }).click()
await a.locator('.md p', { hasText: 'Alice was here.' }).waitFor({ timeout: 5000 })
await bob.getByLabel('Page text').fill('Bob was here.')
await bob.getByRole('button', { name: 'Save' }).click()
checks.conflict = await bob.getByRole('alert').filter({ hasText: 'saved this page while you were editing' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
checks.keptText = (await bob.getByLabel('Page text').inputValue()) === 'Bob was here.'
await bob.locator('.wiki').screenshot({ path: out + '/wiki-conflict.png' })
await bob.getByRole('button', { name: 'Show theirs (drops your changes)' }).click()
// history + restore version 1 (Alice)
await a.getByRole('button', { name: 'History' }).click()
await a.locator('.revs button', { hasText: 'Version 1' }).click()
await a.getByRole('button', { name: 'Restore this version' }).click()
await a.getByRole('button', { name: 'Save' }).click()
checks.restored = await a.locator('.md h4', { hasText: 'Games' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
checks.bobLive = await bob.locator('.md h4', { hasText: 'Games' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
