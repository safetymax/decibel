// Self Expression Update: Profile Studio (Settings > Profile). Alice sets pronouns, a theme, a name
// style, widgets and local time; Bob sees the styled name in chat and everything on her card. Then
// Alice changes her name only on this server (override), which survives a reload.
// Run via tools/e2e/voice.sh <out> tools/e2e/profile.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
async function client(name, invite) {
  const p = await (await b.newContext({ viewport: { width: 1300, height: 860 } })).newPage()
  p.on('pageerror', (e) => errs.push(name + ': ' + String(e)))
  await p.goto(base + '/?invite=' + encodeURIComponent(invite))
  await p.getByPlaceholder('e.g. Main, Gaming, Work').fill(name)
  await p.getByRole('button', { name: 'Create account' }).click()
  await p.getByRole('button', { name: /Claim server|Join server/ }).click()
  await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
  return p
}
const a = await client('Alice', link)
const inv = await a.evaluate(async () => (await window.decibel.app.active.conn.request('invite.create', { max_uses: 1 })).link)
const c = await client('Bob', inv)
const res = {}
// Studio.
await a.keyboard.press('Control+Comma')
await a.getByRole('button', { name: 'Profile', exact: true }).click()
await a.getByLabel(/^Display name/).fill('Alice')
await a.getByPlaceholder('e.g. she/her').fill('she/her')
await a.getByPlaceholder('What are you up to?').fill('raiding tonight')
await a.locator('.themes .sw').nth(1).click()
// Theme shows in the preview before saving (Max: it only updated on save).
await a.waitForTimeout(200)
res.themeLive = await a.locator('.preview .pc').evaluate((el) => el.classList.contains('themed') && getComputedStyle(el).backgroundImage.includes('gradient') && getComputedStyle(el.querySelector('.avwrap')).borderTopColor)
await a.locator('.themes .sw').nth(3).click()
await a.waitForTimeout(200)
res.themeLive2 = await a.locator('.preview .pc').evaluate((el) => getComputedStyle(el.querySelector('.avwrap')).borderTopColor)
// Avatar through the crop dialog (a generated 400x300 picture).
const png = Buffer.from((await a.evaluate(() => { const c = document.createElement('canvas'); c.width = 400; c.height = 300; const x = c.getContext('2d'); x.fillStyle = '#3388ff'; x.fillRect(0, 0, 400, 300); x.fillStyle = '#ffcc00'; x.fillRect(150, 100, 100, 100); return c.toDataURL('image/png') })).split(',')[1], 'base64')
await a.locator('.three .field', { hasText: 'Avatar' }).locator('input[type=file]').setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: png })
await a.getByRole('dialog', { name: 'Fit your avatar' }).waitFor()
await a.getByLabel('Zoom').fill('1.5')
await a.screenshot({ path: out + '/crop.png' })
await a.getByRole('dialog', { name: 'Fit your avatar' }).getByRole('button', { name: 'Apply' }).click()
await a.waitForTimeout(400)
res.cropped = await a.evaluate(async () => { const f = window.decibel.app.myProfile; return !!document.querySelector('.preview .pc .av img') })
// Nameplate picture goes through the crop dialog too (wide strip), then back to a gradient.
await a.locator('label', { hasText: 'Picture' }).locator('input[type=file]').setInputFiles({ name: 'plate.png', mimeType: 'image/png', buffer: png })
res.plateCrop = await a.getByRole('dialog', { name: 'Fit your nameplate' }).waitFor({ timeout: 5000 }).then(() => true, () => false)
if (res.plateCrop) {
  await a.screenshot({ path: out + '/crop-plate.png' })
  await a.getByRole('dialog', { name: 'Fit your nameplate' }).getByRole('button', { name: 'Apply' }).click()
  await a.waitForTimeout(300)
}
res.noOverlayButton = (await a.getByText(/overlay picture/i).count()) === 0
// Nameplate + decoration.
await a.getByRole('button', { name: /Nameplate #ff8f7e/ }).click()
await a.getByRole('button', { name: 'Glow', exact: true }).click()
await a.getByRole('radio', { name: /Pixel/ }).click()
await a.getByRole('button', { name: 'Color my name' }).click()
await a.getByRole('button', { name: /Add a color/ }).click()
await a.getByRole('button', { name: 'Games', exact: true }).click()
await a.getByPlaceholder('Game').fill('Valheim')
await a.getByPlaceholder('Note (e.g. main: healer)').fill('builder')
await a.getByRole('button', { name: 'Links', exact: true }).click()
await a.getByPlaceholder('Label').fill('My site')
await a.getByPlaceholder('https://…').fill('https://example.com')
await a.getByText('Show my local time').click()
await a.screenshot({ path: out + '/studio.png', fullPage: true })
res.previewName = await a.locator('.preview .cn .nt').evaluate((el) => getComputedStyle(el).fontFamily)
await a.getByRole('button', { name: 'Save profile' }).click()
await a.waitForTimeout(1500)
res.saved = await a.locator('.ok').innerText().catch(() => '')
res.err = await a.locator('.form .error-text').allInnerTexts()
// Bob sees it.
await a.evaluate(async () => { const s = window.decibel.app.active; await s.send(s.channels.find((x) => x.name === 'general').id, 'hello from the studio') })
await c.getByRole('button', { name: 'general' }).click()
await c.waitForTimeout(1000)
const author = c.locator('.group', { hasText: 'hello from the studio' }).locator('.author .nt')
res.bobFont = await author.evaluate((el) => getComputedStyle(el).fontFamily)
res.bobGradient = await author.evaluate((el) => getComputedStyle(el).backgroundImage.includes('gradient'))
await author.click()
await c.waitForTimeout(500)
const card = c.locator('.pc').first()
res.card = (await card.innerText()).replace(/\s+/g, ' ')
res.themed = await card.evaluate((el) => el.classList.contains('themed'))
res.cardAvatarImg = await card.locator('.av img').count()
// The whole member card is themed (Max: grey section at the bottom).
res.bottomInside = await card.evaluate((el) => !!el.querySelector('.extra .sec') && el.classList.contains('themed'))
await c.keyboard.press('Escape'); await c.mouse.click(5, 5)
// Alice gives herself a role from her own card (Max: "I can't change my own roles").
await a.evaluate(async () => { await window.decibel.app.active.conn.request('role.create', { name: 'Raid lead', position: 2, perms: '0' }) })
await a.waitForTimeout(500)
await a.evaluate(() => { window.decibel.app.view = 'chat' })
await a.locator('.members .m', { hasText: /alice/i }).first().click()
await a.getByText('Roles', { exact: true }).click()
await a.getByLabel('Raid lead').check()
await a.waitForTimeout(800)
res.selfRole = await a.evaluate(() => { const s = window.decibel.app.active; return s.members[s.token].roles.map((id) => s.roles.find((r) => r.id === id)?.name) })
await a.mouse.click(5, 5)
await a.evaluate(() => { window.decibel.app.view = 'settings'; window.decibel.app.settingsTab = 'profile' })
await a.waitForTimeout(300)
res.bobPlate = await c.locator('.members .m', { hasText: 'ALICE' }).locator('.plate').count().catch(() => 0)
res.bobDeco = await c.locator('.members .m', { hasText: /alice/i }).locator('.deco.glow').count()
res.bobPlate = await c.locator('.members .m', { hasText: /alice/i }).locator('.plate').count()
await c.screenshot({ path: out + '/profile-card.png' })
// Override: name only on this server.
await a.locator('.scope select').selectOption({ index: 1 })
await a.getByLabel(/^Display name/).fill('Ally')
res.overrideChip = await a.getByText(/Only on .* use my main/).count()
await a.getByRole('button', { name: 'Save profile' }).click()
await a.waitForTimeout(1200)
res.serverName = await a.evaluate(() => { const s = window.decibel.app.active; return s.profiles[s.token]?.name })
res.mainName = await a.evaluate(() => window.decibel.app.myProfile.main.name)
await a.reload()
await a.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
await a.waitForTimeout(1500)
res.afterReload = await a.evaluate(() => { const s = window.decibel.app.active; return [s.profiles[s.token]?.name, window.decibel.app.myProfile.main?.name, JSON.stringify(window.decibel.app.myProfile.overrides)] })
const ok = res.plateCrop && res.noOverlayButton && res.bottomInside && res.selfRole?.includes('Raid lead') && !!res.themeLive && res.themeLive !== res.themeLive2 && res.cropped && res.cardAvatarImg === 1 && res.bobPlate === 1 && res.bobDeco === 1 && res.previewName.includes('Silkscreen') && /Saved/.test(res.saved) && res.bobFont.includes('Silkscreen') && res.bobGradient && res.themed
  && /she\/her/.test(res.card) && /Valheim/.test(res.card) && /builder/.test(res.card) && /My site/.test(res.card) && /for them/.test(res.card) && /raiding tonight/.test(res.card)
  && res.overrideChip === 1 && res.serverName === 'Ally' && res.mainName === 'Alice' && res.afterReload[0] === 'Ally' && res.afterReload[1] === 'Alice' && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
