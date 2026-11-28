// Sidebar channel management: + on a category creates a voice channel inside it; the drag handles move
// a text channel into a category, a voice channel between text channels, and reorder categories. Run via: tools/e2e/voice.sh <outdir> tools/e2e/channels.mjs
import { chromium } from 'playwright'
const [link, base = 'http://127.0.0.1:5422', out = '/tmp'] = process.argv.slice(2)
const b = await chromium.launch()
const p = await b.newPage({ viewport: { width: 1300, height: 820 } })
const errs = []; p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
const vcat = await p.evaluate(() => window.decibel.app.active.channels.find((c) => c.kind === 'category' && /voice/i.test(c.name)).name)
await p.getByRole('button', { name: `Create a channel in ${vcat}` }).click()
await p.getByRole('radio', { name: /Voice/ }).click()
await p.getByPlaceholder('Lounge').fill('Raid night')
await p.getByRole('dialog').getByRole('button', { name: 'Create', exact: true }).click()
await p.waitForTimeout(800)
const inCat = await p.evaluate((n) => { const s = window.decibel.app.active; const c = s.channels.find((x) => x.name === 'Raid night'); const k = s.channels.find((x) => x.name === n); return !!c && c.parent_id === k.id }, vcat)
// Drag whole rows in the sidebar (no handles there; real mouse: pointer events). Mid-drag a copy
// of the row floats under the pointer.
let ghostSeen = 0
async function drag(rowSel, text, targetSel, targetText, where = 'center', handle = null) {
  const row = p.locator(rowSel, { hasText: text }).first()
  await row.hover()
  const g = handle ? await row.locator(handle).boundingBox() : await row.boundingBox()
  const t = await p.locator(targetSel, { hasText: targetText }).first().boundingBox()
  const sx = handle ? g.x + g.width / 2 : g.x + 40
  await p.mouse.move(sx, g.y + g.height / 2)
  await p.mouse.down()
  const y = where === 'top' ? t.y + 3 : where === 'bottom' ? t.y + t.height - 3 : t.y + t.height / 2
  await p.mouse.move(t.x + t.width / 2, y, { steps: 8 })
  ghostSeen = Math.max(ghostSeen, await p.locator('.drag-ghost', { hasText: text }).count())
  await p.mouse.up()
  await p.waitForTimeout(700)
}
const st = () => p.evaluate(() => { const s = window.decibel.app.active; const by = (n) => s.channels.find((x) => x.name === n); return { by: Object.fromEntries(s.channels.map((c) => [c.name, { parent: c.parent_id, pos: c.position, id: c.id }])) } })
await drag('.rowwrap', 'random', '.cathdr', vcat)
let S = await st()
const moved = S.by.random.parent === S.by[vcat].id
// A voice channel between two text channels (it stays where it was dropped).
await drag('.rowwrap', 'Lounge', '.rowwrap', 'general', 'bottom')
S = await st()
const tcat = Object.entries(S.by).find(([n, c]) => c.parent === null && n !== vcat && S.by.general.parent === c.id)?.[0]
const order = await p.evaluate(() => [...document.querySelectorAll('.list .rowwrap, .list .cathdr')].map((e) => e.textContent.trim().split(/\s+/)[0]))
const loungeAfterGeneral = S.by.Lounge.parent === S.by.general.parent && S.by.Lounge.pos === S.by.general.pos + 1
// Categories: the voice category above the text category.
await drag('.cathdr', vcat, '.cathdr', tcat, 'top')
S = await st()
const catsSwapped = S.by[vcat].pos < S.by[tcat].pos
console.log('ORDER', JSON.stringify(order))
// No grip handles in the sidebar; plain clicks still work (open channel, fold category).
const grips = await p.locator('.list .grip').count()
await p.locator('.rowwrap', { hasText: 'general' }).locator('.ch').click()
const opened = await p.evaluate(() => { const s = window.decibel.app.active; return s.channels.find((x) => x.id === window.decibel.app.activeChannel[s.hostPort])?.name })
await p.locator('.cathdr', { hasText: tcat }).locator('.cat').click()
const folded = !(await p.locator('.rowwrap', { hasText: 'general' }).count())
await p.locator('.cathdr', { hasText: tcat }).locator('.cat').click()
const ghostsLeft = await p.locator('.drag-ghost').count()
// Server settings > Channels: drag with the grip there.
await p.evaluate(() => { window.decibel.app.view = 'admin' })
await p.getByRole('button', { name: 'Channels', exact: true }).first().click()
await p.waitForTimeout(400)
const adminGrips = await p.locator('.items .grip').count()
await drag('.items li.crow', 'Raid night', '.items li.crow', tcat, 'center', '.grip')
S = await st()
const adminMoved = S.by['Raid night'].parent === S.by[tcat].id
await p.screenshot({ path: out + '/channels-admin.png' })
await p.evaluate(() => { window.decibel.app.view = 'chat' })
await p.locator('.rowwrap', { hasText: 'Raid night' }).hover()
await p.screenshot({ path: out + '/channels.png' })
const res = { inCat, moved, loungeAfterGeneral, catsSwapped, ghostSeen, grips, opened, folded, ghostsLeft, adminGrips, adminMoved, errs }
const ok = inCat && moved && loungeAfterGeneral && catsSwapped && ghostSeen === 1 && grips === 0 && opened === 'general' && folded && ghostsLeft === 0 && adminGrips > 3 && adminMoved && !errs.length
console.log(JSON.stringify({ ok, ...res }))
await b.close()
process.exit(ok ? 0 : 1)
