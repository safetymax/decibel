// Coming from Discord: the guide on Home, turning on Discord shortcuts there, Ctrl+Shift+D deafens and
// Ctrl+Shift+M mutes in voice, Ctrl+Alt+Shift+D still opens debug, ↑ in an empty box edits the last
// message, Ctrl+/ opens the shortcut list. Run via: tools/e2e/voice.sh <out> tools/e2e/discordmode.mjs
import { chromium } from 'playwright'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: discordmode.mjs took over 90 s'); process.exit(1) }, 90000).unref()
const b = await chromium.launch({ args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] })
const errs = []
const p = await (await b.newContext({ viewport: { width: 1300, height: 820 }, permissions: ['microphone'] })).newPage()
p.on('pageerror', (e) => errs.push(String(e)))
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
await p.evaluate(() => { window.decibelVoice.settings.testTone = true })
const checks = {}
// the guide
await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } })
await p.getByRole('button', { name: 'Coming from Discord' }).click()
checks.guide = await p.getByRole('heading', { name: 'Three real differences' }).isVisible()
await p.locator('main.pane').screenshot({ path: out + '/discord-guide.png' })
await p.getByRole('switch', { name: 'Discord shortcuts' }).check({ force: true })
checks.setting = await p.evaluate(() => window.decibel.app.settings.discordKeys === true)
// voice shortcuts
await p.evaluate(() => { window.decibel.app.view = 'chat' })
await p.getByRole('button', { name: /Lounge/ }).first().click()
await p.waitForFunction(() => window.decibelVoice.status === 'connected', null, { timeout: 15000 })
const deaf0 = await p.evaluate(() => window.decibelVoice.deafened)
await p.keyboard.press('Control+Shift+D')
checks.deafens = await p.waitForFunction((d) => window.decibelVoice.deafened !== d, deaf0, { timeout: 3000 }).then(() => true, () => false)
checks.noDebug = await p.evaluate(() => !window.decibel.app.debugOpen)
await p.keyboard.press('Control+Shift+D') // back
const mute0 = await p.evaluate(() => window.decibelVoice.muted)
await p.keyboard.press('Control+Shift+M')
checks.mutes = await p.waitForFunction((m) => window.decibelVoice.muted !== m, mute0, { timeout: 3000 }).then(() => true, () => false)
await p.keyboard.press('Control+Alt+Shift+D')
checks.debugMoved = await p.evaluate(() => window.decibel.app.debugOpen === true)
await p.keyboard.press('Control+Alt+Shift+D')
// ↑ edits the last message
await p.evaluate(() => { window.decibelScreen.room = false; const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id) })
const box = p.getByPlaceholder(/Message #/)
await box.fill('typo in thsi'); await box.press('Enter')
await p.locator('.msg', { hasText: 'typo in thsi' }).waitFor({ timeout: 5000 })
await p.waitForTimeout(300)
await box.press('ArrowUp')
checks.editLast = await p.getByText('Editing a message.').isVisible() && (await box.inputValue()) === 'typo in thsi'
await box.press('Escape')
// Ctrl+/ -> shortcut list
await p.keyboard.press('Control+/')
checks.list = await p.getByText('Deafen or undeafen').waitFor({ timeout: 3000 }).then(() => true, () => false)
const ok = Object.values(checks).every(Boolean) && !errs.length
console.log(JSON.stringify({ ok, checks, errs }))
await b.close(); process.exit(ok ? 0 : 1)
