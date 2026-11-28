// The moth mascot (Max 2026-11-26): Home's empty inbox shows Rosie on dark themes and Dusk on light ones by
// default; Settings > Appearance > Mascot switches (Luna, Mark, None). Screenshots of the picker and Home.
// Run via: tools/e2e/voice.sh <outdir> tools/e2e/mascot.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: mascot.mjs took over 60 s'); process.exit(1) }, 60000).unref()
const b = await chromium.launch()
const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
// Empty inbox: mark everything read (dev data has unread channels).
await p.evaluate(() => { const s = window.decibel.app.active; for (const c of s.channels) s.unread[c.id] = false; s.mentions = []; window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } })
const moth = () => p.evaluate(() => document.querySelector('.caught .moth svg')?.getAttribute('aria-label') ?? (document.querySelector('.caught .moth svg') ? 'mark' : null))
const checks = {}
await p.locator('.caught').waitFor({ timeout: 5000 })
checks.darkRosie = (await moth()) === 'Rosie the moth'
await p.screenshot({ path: out + '/mascot-home-dusk.png' })
await p.evaluate(async () => { const { BUILTIN_THEMES } = await import('/src/lib/theme.ts'); window.decibel.app.setTheme(BUILTIN_THEMES.find((t) => t.name === 'Dawn')) })
await p.waitForTimeout(200)
checks.lightDusk = (await moth()) === 'Dusk the moth'
await p.screenshot({ path: out + '/mascot-home-dawn.png' })
await p.evaluate(async () => { const { BUILTIN_THEMES } = await import('/src/lib/theme.ts'); window.decibel.app.setTheme(BUILTIN_THEMES.find((t) => t.name === 'Dusk')) })
await p.evaluate(() => window.decibel.app.openSettings('appearance'))
const group = p.getByRole('radiogroup', { name: 'Mascot' })
await group.waitFor({ timeout: 5000 })
checks.sixChoices = (await group.getByRole('radio').count()) === 6
await group.getByRole('radio', { name: /Luna/ }).click()
await p.screenshot({ path: out + '/mascot-settings.png' })
checks.saved = await p.evaluate(() => window.decibel.app.settings.mascot) === 'luna'
await p.evaluate(() => { window.decibel.app.view = 'home' })
await p.locator('.caught').waitFor({ timeout: 5000 })
checks.luna = (await moth()) === 'Luna the moth'
// seasonal touches (opt-in): the Home moth gets a scarf/flower/leaf, except in summer (June-August)
const plainLen = (await p.locator('.caught .moth').innerHTML()).length
await p.evaluate(() => window.decibel.app.set('mothSeasons', true))
await p.waitForTimeout(150)
const seasonLen = (await p.locator('.caught .moth').innerHTML()).length
checks.season = [5, 6, 7].includes(new Date().getMonth()) ? seasonLen === plainLen : seasonLen > plainLen
await p.locator('.caught').screenshot({ path: out + '/mascot-season.png' })
await p.evaluate(() => window.decibel.app.set('mascot', 'off'))
await p.waitForTimeout(150)
checks.none = (await p.locator('.caught .moth').count()) === 0
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close()
process.exit(ok ? 0 : 1)
