// Emoji picker: full set, vertical scrolling only, category tabs jump, search, recent row, reactions.
// Run via tools/e2e/voice.sh <out> tools/e2e/emoji.mjs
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
await p.getByRole('button', { name: 'general' }).click()
const res = {}
const t0 = Date.now()
await p.getByRole('button', { name: 'Emoji', exact: true }).click()
await p.waitForFunction(() => document.querySelectorAll('.picker .grid button').length > 100, null, { timeout: 10000 }).catch(() => {})
res.openMs = Date.now() - t0
// Lazy: only categories near the view exist as buttons at first; the full set is in the data.
res.rendered = await p.locator('.picker .grid button').count()
res.count = await p.evaluate(async () => (await import('/src/lib/emoji.ts')).loadEmoji().then((g) => g.reduce((n, x) => n + x.items.length, 0)))
res.scroll = await p.locator('.picker .body').evaluate((el) => ({ v: el.scrollHeight > el.clientHeight, h: el.scrollWidth > el.clientWidth }))
res.tabs = await p.locator('.picker [role=tab]').count()
await p.getByRole('tab', { name: 'Food & Drink' }).click()
await p.waitForTimeout(200)
res.scrolled = await p.locator('.picker .body').evaluate((el) => el.scrollTop > 500)
res.activeTab = await p.locator('.picker [role=tab][aria-selected=true]').getAttribute('aria-label')
res.foodShown = await p.locator('.picker .grid button', { hasText: '🍕' }).count()
// Jumping backwards works too (sticky headers used to block it).
await p.getByRole('tab', { name: 'Smileys & Emotion' }).click()
await p.waitForTimeout(200)
res.backTab = await p.locator('.picker [role=tab][aria-selected=true]').getAttribute('aria-label')
res.backTop = await p.locator('.picker .body').evaluate((el) => el.scrollTop < 400)
await p.getByRole('tab', { name: 'Food & Drink' }).click()
await p.waitForTimeout(200)
await p.locator('.picker .body').evaluate((el) => { el.scrollTop = el.scrollHeight })
await p.waitForTimeout(300)
res.flagsShown = await p.locator('.picker .grid button[aria-label^="flag"]').count()
await p.screenshot({ path: out + '/emoji-picker.png' })
await p.getByLabel('Search emoji').fill('thumbs up')
await p.locator('.picker .grid button', { hasText: '👍' }).first().click()
res.inserted = (await p.locator('textarea').first().inputValue()).includes('👍')
await p.getByRole('button', { name: 'Emoji', exact: true }).click()
res.recent = await p.locator('.picker [data-sec=recent] + .sec + .grid button').first().innerText()
await p.keyboard.press('Escape')
// Reaction picker on a message.
await p.locator('textarea').first().press('Enter')
await p.waitForTimeout(600)
await p.locator('.msg').last().hover()
const msgBox = await p.locator('.msg').last().boundingBox()
const scrollBefore = await p.locator('.msgs, .list, [class*=scroll]').first().evaluate((el) => el.scrollTop).catch(() => 0)
await p.locator('.msg').last().getByRole('button', { name: 'Add reaction' }).click()
await p.waitForTimeout(400)
// The picker sits next to the button on screen and the message stays where it was.
const pk = await p.locator('.picker').boundingBox()
const msgAfter = await p.locator('.msg').last().boundingBox()
res.reactPickerOnScreen = pk.y >= 0 && pk.y + pk.height <= 820
res.messageStayed = Math.abs(msgAfter.y - msgBox.y) < 2
res.reactPickerScrollH = await p.locator('.picker .body').evaluate((el) => el.scrollWidth > el.clientWidth)
await p.screenshot({ path: out + '/emoji-react.png' })
const ok = res.backTab === 'Smileys & Emotion' && res.backTop && res.reactPickerOnScreen && res.messageStayed && res.count > 1500 && res.rendered < 1000 && res.foodShown === 1 && res.flagsShown > 50 && res.scroll.v && !res.scroll.h && res.tabs >= 9 && res.scrolled && res.activeTab === 'Food & Drink' && res.inserted && res.recent === '👍' && res.reactPickerScrollH === false && !errs.length
console.log(JSON.stringify({ ok, ...res, errs }))
await b.close()
process.exit(ok ? 0 : 1)
