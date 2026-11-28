// Community directories: the owner lists the server, `decibel directory build` makes a directory file,
// a local web server hosts it (plus a tampered copy). Bob adds it under Home > Find communities, sees
// the entry (the tampered one left out) and Join opens the normal join flow with the right fingerprint.
// Run via: tools/e2e/voice.sh <out> tools/e2e/directory.mjs
import { chromium } from 'playwright'
import http from 'node:http'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const checks = {}
setTimeout(() => { console.error('WATCHDOG: directory.mjs took over 90 s', JSON.stringify(checks)); process.exit(1) }, 90000).unref()
const b = await chromium.launch(); const errs = []
async function page() { const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage(); p.on('pageerror', (e) => errs.push(String(e))); return p }
const a = await page()
await a.goto(base + '/?invite=' + encodeURIComponent(link))
await a.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await a.getByRole('button', { name: 'Create account' }).click()
await a.getByRole('button', { name: /Claim server|Join server/ }).click()
await a.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
const srv = 'http://127.0.0.1:7711'
checks.offFirst = (await fetch(srv + '/api/listing')).status === 404
await a.evaluate(() => window.decibel.app.active.conn.request('server.config.set', { patch: { directory: { listed: true, about: 'Friday games night', tags: ['games', 'friends'], lang: 'en' } } }))
const listing = await (await fetch(srv + '/api/listing')).json()
checks.listed = listing.about === 'Friday games night' && !!listing.sig
// build the directory with the CLI, host it (and a tampered copy) with CORS
const tmp = fs.mkdtempSync('/tmp/dbdir-')
fs.writeFileSync(tmp + '/servers.txt', `# test\n${srv} ${listing.fingerprint}\n`)
execFileSync('../data/decibel-dev', ['directory', 'build', tmp + '/servers.txt', '--name', 'Test list', '--by', 'e2e', '--out', tmp + '/directory.json'], { stdio: 'inherit' })
const dir = JSON.parse(fs.readFileSync(tmp + '/directory.json', 'utf8'))
checks.built = dir.entries.length === 1 && dir.name === 'Test list'
const tampered = { ...dir, name: 'Tampered', entries: [{ ...dir.entries[0], members: 9000 }] }
const web = http.createServer((req, res) => {
  res.setHeader('Access-Control-Allow-Origin', '*'); res.setHeader('Content-Type', 'application/json')
  res.end(JSON.stringify(req.url === '/bad.json' ? tampered : dir))
}).listen(7790, '127.0.0.1')
// Bob: a fresh account with no servers
const bob = await page()
await bob.goto(base + '/')
await bob.getByPlaceholder('e.g. Main, Gaming, Work').fill('Bob')
await bob.getByRole('button', { name: 'Create account' }).click()
await bob.waitForFunction(() => !!window.decibel?.app, null, { timeout: 10000 })
await bob.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'directories' } })
const v = bob.getByTestId('directories')
checks.emptyFirst = await v.getByText('No directories yet').waitFor({ timeout: 5000 }).then(() => true, () => false)
await v.getByLabel('Directory address').fill('http://127.0.0.1:7790/bad.json')
await v.getByTestId('dir-add').click()
checks.tamperedLeftOut = await v.getByText(/1 entry was left out/).waitFor({ timeout: 5000 }).then(() => true, () => false) && (await v.getByTestId('dir-entry').count()) === 0
await v.getByLabel('Directory address').fill('http://127.0.0.1:7790/directory.json')
await v.getByTestId('dir-add').click()
const entry = v.getByTestId('dir-entry').filter({ hasText: 'Friday games night' })
checks.entryShown = await entry.waitFor({ timeout: 5000 }).then(() => true, () => false)
checks.tags = (await entry.innerText()).includes('friends')
await bob.locator('main.pane').screenshot({ path: out + '/directory.png' })
await entry.getByRole('button', { name: 'Join' }).click()
checks.joinFlow = await bob.waitForFunction((fp) => window.decibel.app.pendingInvite?.fp === fp, listing.fingerprint, { timeout: 5000 }).then(() => true, () => false)
checks.remembered = await bob.evaluate(() => window.decibel.app.settings.directories.length === 2)
web.close()
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
