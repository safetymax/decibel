// Admin panel walk-through (run by tools/e2e/admin-panel.sh): sign in with the one-time link, every
// page renders without console errors (CSP violations count), Dusk + Dawn screenshots, an invite
// is made and deleted, the used link doesn't sign in twice, mobile width has no sideways scroll.
import { chromium } from 'playwright'
import http from 'node:http'
// Fake Discord on 7719 (the server is started with DECIBEL_DISCORD_API pointing here, --dev only).
const G = '123456789012345678'
http.createServer((req, res) => {
  const u = new URL(req.url, 'http://x')
  const send = (o) => { res.setHeader('content-type', 'application/json'); res.end(JSON.stringify(o)) }
  if (req.headers.authorization !== 'Bot good.tok.en' && u.pathname.startsWith('/api/')) { res.statusCode = 401; return res.end('{}') }
  if (u.pathname === `/api/guilds/${G}`) return send({ id: G, name: 'Raiders', roles: [{ id: G, name: '@everyone', permissions: '3263553' }, { id: '2', name: 'Officer', position: 1, permissions: '8192', color: 16711680 }], emojis: [] })
  if (u.pathname === `/api/guilds/${G}/channels`) return send([{ id: '10', type: 4, name: 'Raid', position: 0 }, { id: '11', type: 0, name: 'strats', position: 0, parent_id: '10' }, { id: '12', type: 2, name: 'Raid Voice', position: 1, parent_id: '10' }])
  if (u.pathname === '/api/channels/11/messages') {
    if (u.searchParams.get('after') !== '0') return send([])
    return send(Array.from({ length: 40 }, (_, i) => ({ id: String(1000 + 39 - i), type: 0, content: 'old message ' + (40 - i), timestamp: new Date(Date.UTC(2024, 1, 1, 10, 39 - i)).toISOString(), author: { id: String(i % 3), username: ['lea', 'tom', 'kai'][i % 3] } })))
  }
  res.statusCode = 404; res.end('{}')
}).listen(7719, '127.0.0.1')
const [link, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const ctx = await b.newContext({ viewport: { width: 1280, height: 860 }, colorScheme: 'dark' })
const p = await ctx.newPage()
p.on('pageerror', (e) => errs.push(String(e)))
p.on('console', (m) => { if (m.type() === 'error') errs.push(m.text()) })
const res = {}
await p.goto(link)
await p.getByTestId('status').waitFor({ timeout: 10000 })
res.addressClean = !p.url().includes('code=')
res.status = await p.getByTestId('status').innerText()
res.setupShown = await p.getByRole('link', { name: 'Open in Decibel' }).count()
// H1: the first-start checklist (nothing done yet on a fresh server; the reach step fills in later)
res.checklist = await p.getByTestId('checklist').innerText().then((t) => /[01] of 4 done/.test(t) && t.includes('Become the owner'), () => false)
// H4: grouped sidebar
res.navGroups = await p.locator('nav .navh').allInnerTexts().then((h) => h.join('|').toLowerCase() === 'your server|people|getting in|extras')
await p.screenshot({ path: out + '/admin-overview.png', fullPage: true })
for (const page of ['health', 'invites', 'reach', 'discord', 'music', 'directories', 'banlists', 'storage', 'backups', 'settings', 'logs']) {
  await p.goto(link.split('#')[0] + '#' + page)
  await p.waitForTimeout(page === 'reach' ? 3500 : 800)
  await p.screenshot({ path: `${out}/admin-${page}.png`, fullPage: true })
  if (page === 'reach') res.reachNoConfigWords = !(await p.locator('main').innerText()).match(/\[network\] port_mapping =|Settings >/)
  if (page === 'reach') res.reachLoopback = (await p.locator('main').innerText()).includes('only accepts connections from this computer')
  if (page === 'settings') res.portField = (await p.locator('input[name=port]').inputValue({ timeout: 3000 }).catch(() => '')) === '7712'
  if (page === 'music') res.botsPage = (await p.getByRole('heading', { name: 'Bots' }).count()) === 1 && (await p.getByText(/Helper ·/).count()) === 1
}
// H2: reach fixes as buttons (mocked answer: this test server listens on 127.0.0.1)
await p.route('**/admin/api/reach', (r) => r.fulfill({ json: { verdict: 'no', mapping: 'automatic port opening is off', checks: [], fix: ['Automatic port opening is off.'], actions: ['port_mapping', 'public_host'] } }))
await p.goto(link.split('#')[0] + '#overview')
await p.goto(link.split('#')[0] + '#reach')
res.reachActions = await p.getByRole('button', { name: 'Turn automatic port opening on' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
await p.locator('#ph input[name=public_host]').fill('friends.example.org')
await p.locator('#ph').getByRole('button', { name: 'Save' }).click()
res.restartOffered = await p.getByTestId('restart-now').waitFor({ timeout: 5000 }).then(() => true, () => false)
await p.screenshot({ path: out + '/admin-reach-actions.png', fullPage: true })
await p.unroute('**/admin/api/reach')
await p.goto(link.split('#')[0] + '#settings')
res.publicHostSaved = (await p.locator('input[name=public_host]').inputValue()) === 'friends.example.org'
await p.locator('input[name=public_host]').fill('')
await p.getByRole('button', { name: 'Save' }).click()
await p.getByText('Saved').waitFor({ timeout: 5000 })
// Directories: list the server, describe it; /api/listing then answers with a signed listing
await p.goto(link.split('#')[0] + '#directories')
res.notListedFirst = (await fetch('http://127.0.0.1:7712/api/listing')).status === 404
await p.locator('#dtoggle').click()
await p.locator('#dlink').waitFor({ timeout: 5000 }).catch(() => {})
await p.locator('#dabout').fill('A test server for friends')
await p.locator('#dtags').fill('games, Test')
await p.locator('#dlang').fill('en')
await p.locator('#dsave').click()
await p.waitForTimeout(600)
{
  const r = await fetch('http://127.0.0.1:7712/api/listing'); const l = r.status === 200 ? await r.json() : {}
  res.listing = l.about === 'A test server for friends' && l.tags?.join(',') === 'games,test' && l.lang === 'en' && /^decibel:\/\//.test(l.link) && !!l.sig
}
await p.screenshot({ path: out + '/admin-directories-on.png', fullPage: true })
await p.locator('#dtoggle').click()
await p.waitForTimeout(500)
res.unlisted = (await fetch('http://127.0.0.1:7712/api/listing')).status === 404
// From Discord: a token-shaped value shows the 'add the bot' link (no request to Discord).
await p.goto(link.split('#')[0] + '#discord')
await p.locator('#tok').fill(Buffer.from('1187654321098765432').toString('base64').replace(/=+$/, '') + '.abc.def')
await p.locator('#tok').dispatchEvent('change')
res.discordBotLink = await p.getByRole('link', { name: 'open this link' }).getAttribute('href', { timeout: 5000 }).catch(() => '')
res.discordBotLink = res.discordBotLink.includes('client_id=1187654321098765432')
await p.screenshot({ path: out + '/admin-discord-bot.png', fullPage: true })
await p.locator('#tok').fill('good.tok.en')
await p.locator('#gid').fill(G)
await p.getByRole('button', { name: 'Show what comes over' }).click()
await p.getByText('From “Raiders”').waitFor({ timeout: 5000 })
p.once('dialog', (d) => d.accept())
await p.getByRole('button', { name: 'Bring it over' }).click()
res.discordHistory = await p.getByText('Messages of “Raiders” are here').waitFor({ timeout: 15000 }).then(() => true, () => false)
res.discordCount = (await p.locator('#job').innerText()).includes('40 messages')
await p.screenshot({ path: out + '/admin-discord-done.png', fullPage: true })
await p.goto(link.split('#')[0] + '#invites')
await p.getByRole('button', { name: 'Make invite' }).click()
await p.getByText('Your new invite.').waitFor({ timeout: 5000 })
// (one more row: the directory listing's public invite, made above)
res.inviteRows = await p.locator('tbody tr').count()
p.once('dialog', (d) => d.accept())
await p.getByRole('button', { name: 'Delete' }).first().click()
await p.waitForTimeout(600)
res.afterDelete = await p.locator('tbody tr').count()
await p.goto(link.split('#')[0] + '#logs')
await p.waitForTimeout(800)
res.logLines = await p.locator('#logbox').innerText().then((t) => t.split('\n').length)
// Backups: make one, it's listed.
await p.goto(link.split('#')[0] + '#backups')
await p.getByRole('button', { name: 'Make a backup now' }).click()
await p.getByRole('link', { name: 'Download' }).first().waitFor({ timeout: 10000 })
res.backups = await p.getByRole('link', { name: 'Download' }).count()
await p.screenshot({ path: out + '/admin-backups-made.png', fullPage: true })
// Settings: rename, then restart; the page comes back signed in.
await p.goto(link.split('#')[0] + '#settings')
await p.getByLabel('Server name').fill('Friday Club')
await p.getByRole('button', { name: 'Save' }).click()
await p.getByText('Saved').waitFor({ timeout: 5000 })
res.renamed = (await p.locator('#srv-name').innerText()) === 'Friday Club'
p.once('dialog', (d) => d.accept())
await p.getByRole('button', { name: 'Restart' }).click()
await p.getByRole('heading', { name: 'Restarting…' }).waitFor({ timeout: 5000 })
res.backAfterRestart = await p.locator('input[name=port]').waitFor({ timeout: 30000 }).then(() => true, () => false)
res.nameAfterRestart = await p.locator('#srv-name').innerText()
// Dawn
await p.goto(link.split('#')[0] + '#overview')
await p.getByRole('button', { name: 'Light mode' }).click()
await p.waitForTimeout(400)
res.theme = await p.evaluate(() => document.documentElement.dataset.theme)
await p.screenshot({ path: out + '/admin-overview-dawn.png', fullPage: true })
await p.goto(link.split('#')[0] + '#health')
await p.waitForTimeout(800)
await p.screenshot({ path: out + '/admin-health-dawn.png', fullPage: true })
// Phone width
await p.setViewportSize({ width: 390, height: 800 })
await p.goto(link.split('#')[0] + '#overview')
await p.waitForTimeout(800)
res.sideScroll = await p.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)
await p.screenshot({ path: out + '/admin-mobile.png', fullPage: true })
// The used link doesn't work again (fresh browser).
const p2 = await (await b.newContext()).newPage()
await p2.goto(link)
await p2.waitForTimeout(1500)
res.reuseBlocked = (await p2.locator('#signin-msg').innerText()).includes('used up')
const ok = res.reachLoopback && res.restartOffered && res.publicHostSaved && res.checklist && res.navGroups && res.reachNoConfigWords && res.reachActions && res.portField && res.backups >= 1 && res.renamed && res.backAfterRestart && res.nameAfterRestart === 'Friday Club' && res.addressClean && res.status.length > 5 && res.setupShown === 1 && res.inviteRows === 2 && res.afterDelete === 1 && res.notListedFirst && res.listing && res.unlisted && res.logLines > 2 && res.theme === 'light' && !res.sideScroll && res.reuseBlocked && res.discordBotLink && res.discordHistory && res.discordCount && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
