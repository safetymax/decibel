// Move my server: back up the test server, restore it on 7712 (same key), the owner sets moved_to;
// the app switches by itself and says so. Then a server with a DIFFERENT key on 7713: the app must
// not switch (no silent trust). Run via: tools/e2e/voice.sh <out> tools/e2e/moved.mjs
import { chromium } from 'playwright'
import { execFileSync, spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
const [link, base, out = '/tmp'] = process.argv.slice(2)
const kids = []
let T = ''
const bye = (code) => { for (const k of kids) try { k.kill() } catch {} if (T) try { rmSync(T, { recursive: true, force: true }) } catch {} process.exit(code) }
setTimeout(() => { console.error('WATCHDOG: moved.mjs took over 120 s'); bye(1) }, 120000).unref()
process.on('uncaughtException', (e) => { console.error(e); bye(1) }); process.on('unhandledRejection', (e) => { console.error(e); bye(1) })
const bin = '../data/decibel-dev'
T = mkdtempSync(join(tmpdir(), 'decibel-move-'))
const b = await chromium.launch(); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 800 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
const checks = {}
// move: backup -> restore -> start the copy on 7712
execFileSync(bin, ['backup', '--config', '../data/vtest/decibel.toml', '--data', '../data/vtest', '--out', T + '/b.zip'])
execFileSync(bin, ['restore', T + '/b.zip', '--into', T + '/new'])
async function serve(port, dataDir, cfg) {
  const k = spawn(bin, ['--dev', '--listen', '127.0.0.1:' + port, '--data', dataDir, '--config', cfg], { stdio: ['ignore', 'pipe', 'pipe'] })
  k.on('exit', (c) => { if (c) console.error('server ' + port + ' exited', c) })
  kids.push(k)
  await new Promise((ok, no) => { let log = ''; const on = (d) => { log += d; if (/listening|dev: http/.test(log)) ok() }; k.stdout.on('data', on); k.stderr.on('data', on); setTimeout(() => no(new Error('server ' + port + ' did not start: ' + log.slice(-400))), 15000) })
}
await serve(7712, T + '/new/data', T + '/new/decibel.toml')
await p.evaluate(() => window.decibel.app.active.conn.request('server.config.set', { patch: { server: { moved_to: '127.0.0.1:7712' } } }))
checks.switched = await p.waitForFunction(() => window.decibel.app.active?.hostPort === '127.0.0.1:7712' && window.decibel.app.active.status === 'ready', null, { timeout: 30000 }).then(() => true, () => false)
const dbg = await p.evaluate(() => ({ notice: window.decibel.app.moveNotice, host: window.decibel.app.active?.hostPort, moved: window.decibel.app.active?.server?.moved_to })); console.error('DBG', JSON.stringify(dbg))
checks.notice = await p.getByText(/moved to 127.0.0.1:7712\. Decibel switched over/).count() === 1
checks.savedOnce = await p.evaluate(() => window.decibel.app.servers.length === 1)
await p.screenshot({ path: out + '/moved.png' })
// a different server (new key) on 7713: announced as the new home -> refused
execFileSync('mkdir', ['-p', T + '/other'])
await serve(7713, T + '/other', T + '/other/decibel.toml')
await p.evaluate(() => window.decibel.app.active.conn.request('server.config.set', { patch: { server: { moved_to: '127.0.0.1:7713' } } }))
checks.refused = await p.getByText(/different server key\. Decibel did not switch/).waitFor({ timeout: 30000 }).then(() => true, () => false)
checks.stayed = await p.evaluate(() => window.decibel.app.active?.hostPort === '127.0.0.1:7712')
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); bye(ok ? 0 : 1)
