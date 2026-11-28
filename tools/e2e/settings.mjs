// Settings rework: search finds a section, text size changes the root font, compact + clock apply,
// Home > Your setup shows a section inline (no jump into Settings), Ctrl+, opens Settings, Esc closes.
// Run via tools/e2e/voice.sh <out> tools/e2e/settings.mjs
import { chromium } from 'playwright'
const [link, base, out] = process.argv.slice(2)
const b = await chromium.launch(); const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 820 } })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 30000 })
const res = {}
const view = () => p.evaluate(() => window.decibel.app.view)

// Home's sidebar has one Settings entry (P3); first steps open a section inline (Voice settings).
await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } })
res.homeSettingsLinks = await p.locator('aside[aria-label="Home navigation"] .nv').allInnerTexts().then((l) => l.filter((x) => /Profile|Accounts|Voice|Notifications|Privacy|Appearance|All settings/.test(x)).length)
await p.getByRole('button', { name: 'Voice settings' }).first().click()
await p.waitForTimeout(300)
res.inlineView = await view()
res.inlineSection = await p.locator('.pane.setup [data-section]').getAttribute('data-section')
res.inlineHasMic = await p.getByText('Test my microphone').count()
await p.screenshot({ path: out + '/settings-home-inline.png' })
// "All settings" goes to Settings on the same section.
await p.getByRole('button', { name: 'All settings' }).first().click()
await p.waitForTimeout(300)
res.allView = await view()
res.allTab = await p.evaluate(() => window.decibel.app.settingsTab)

// Search.
await p.getByPlaceholder('Search settings').fill('push to talk')
await p.waitForTimeout(200)
res.searchNav = await p.locator('nav[aria-label="Settings sections"] button').allInnerTexts()
await p.getByPlaceholder('Search settings').fill('tray')
await p.waitForTimeout(200)
res.trayHits = await p.locator('nav[aria-label="Settings sections"] button:not(.back)').count() // desktop-only: none in the browser
await p.getByPlaceholder('Search settings').fill('')

// Appearance: text size, compact, clock, headings.
await p.getByRole('button', { name: 'Appearance' }).click()
const fs0 = await p.evaluate(() => getComputedStyle(document.documentElement).fontSize)
await p.getByLabel('Text size').fill('1.2')
await p.waitForTimeout(200)
res.fontBefore = fs0
res.fontAfter = await p.evaluate(() => getComputedStyle(document.documentElement).fontSize)
await p.getByRole('switch', { name: 'Compact messages' }).check()
res.compact = await p.evaluate(() => document.documentElement.hasAttribute('data-compact'))
await p.getByRole('radio', { name: '24 hour' }).click()
res.clock = await p.evaluate(() => window.decibel.app.settings.clock)
await p.getByRole('radio', { name: 'Same as text' }).click()
res.plainHeadings = await p.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--db-font-display').includes('Atkinson'))
await p.screenshot({ path: out + '/settings-appearance.png' })

// Notifications: kinds are off-able; Privacy typing toggle saves.
await p.getByRole('button', { name: 'Privacy & safety' }).click()
await p.getByRole('switch', { name: "Show when I'm typing" }).uncheck()
res.sendTyping = await p.evaluate(() => window.decibel.app.settings.sendTyping)
await p.getByRole('button', { name: 'Keyboard shortcuts' }).click()
res.keysRows = await p.locator('[data-section="keys"] tr').count()
await p.screenshot({ path: out + '/settings-keys.png' })

// Settings persist across a reload.
await p.waitForTimeout(500)
await p.reload()
await p.waitForFunction(() => window.decibel?.app?.ready, null, { timeout: 30000 })
res.persisted = await p.evaluate(() => { const s = window.decibel.app.settings; return s.textScale === 1.2 && s.compact === true && s.clock === '24' && s.sendTyping === false })

// Ctrl+, opens Settings, Esc closes it.
await p.evaluate(() => { window.decibel.app.view = 'home' })
await p.keyboard.press('Control+Comma')
await p.waitForTimeout(200)
res.ctrlComma = await view()
await p.keyboard.press('Escape')
await p.waitForTimeout(200)
res.esc = await view()

const ok = res.homeSettingsLinks === 0 && res.inlineView === 'home' && res.inlineSection === 'voice' && res.inlineHasMic > 0 && res.allView === 'settings' && res.allTab === 'voice'
  && res.searchNav.some((t) => t.includes('Voice & audio')) && res.searchNav.some((t) => t.includes('Keyboard shortcuts')) && !res.searchNav.some((t) => t.includes('Appearance'))
  && res.trayHits === 0 && res.fontBefore === '16px' && res.fontAfter === '19.2px' && res.compact && res.clock === '24' && res.plainHeadings
  && res.sendTyping === false && res.keysRows >= 9 && res.persisted && res.ctrlComma === 'settings' && res.esc !== 'settings' && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
