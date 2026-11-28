// Accessibility audit (axe-core, WCAG 2 A/AA) over the main views in Dusk and Dawn: Home, a text
// channel, settings, a member card, channel settings, Find communities. Prints the violations; fails
// on serious or critical ones. Run via: tools/e2e/voice.sh <out> tools/e2e/a11y.mjs
import { chromium } from 'playwright'
import AxeBuilder from '@axe-core/playwright'
import { writeFileSync } from 'node:fs'
const [link, base, out = '/tmp'] = process.argv.slice(2)
setTimeout(() => { console.error('WATCHDOG: a11y.mjs took over 150 s'); process.exit(1) }, 150000).unref()
const b = await chromium.launch()
const ctx = await b.newContext({ viewport: { width: 1300, height: 850 } })
const p = await ctx.newPage()
await p.goto(base + '/?invite=' + encodeURIComponent(link))
await p.getByPlaceholder('e.g. Main, Gaming, Work').fill('Alice')
await p.getByRole('button', { name: 'Create account' }).click()
await p.getByRole('button', { name: /Claim server|Join server/ }).click()
await p.waitForFunction(() => window.decibel?.app?.active?.status === 'ready', null, { timeout: 20000 })
const views = {
  home: async () => { await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'overview' } }) },
  chat: async () => { await p.evaluate(() => { const s = window.decibel.app.active; window.decibel.app.openChannel(s, s.channels.find((c) => c.name === 'general').id) }) },
  settings: async () => { await p.evaluate(() => window.decibel.app.openSettings('voice')) },
  memberCard: async () => { await views.chat(); await p.waitForTimeout(300); await p.locator('.members, [aria-label="Members"]').getByText('Alice', { exact: true }).first().click() },
  channelSettings: async () => { await views.chat(); await p.locator('.ch', { hasText: 'general' }).first().hover(); await p.getByRole('button', { name: 'Edit general' }).click() },
  serverSettings: async () => { await views.chat(); await p.evaluate(() => { window.decibel.app.view = 'admin' }) },
  friends: async () => { await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'friends' } }) },
  saved: async () => { await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'saved' } }) },
  discordGuide: async () => { await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'discord' } }) },
  safety: async () => { await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'safety' } }); await p.getByTestId('safety').getByRole('button', { name: /Decibel Server/ }).click(); await p.waitForTimeout(400); await p.screenshot({ path: out + '/safety.png' }) },
  joinDialog: async () => { await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.joinOpen = true }) },
  directories: async () => { await p.evaluate(() => { window.decibel.app.view = 'home'; window.decibel.app.homeView = { kind: 'directories' } }) },
}
const report = {}
let bad = 0
for (const theme of ['dusk', 'dawn']) {
  await p.evaluate((t) => window.decibel.debug.theme(t === 'dawn' ? 'Dawn' : 'Dusk'), theme)
  for (const [name, open] of Object.entries(views)) {
    await p.keyboard.press('Escape'); await p.mouse.click(5, 845); await p.evaluate(() => { window.decibel.app.joinOpen = false })
    await open(); await p.waitForTimeout(500)
    const r = await new AxeBuilder({ page: p }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()
    for (const v of r.violations) {
      const key = `${v.impact} ${v.id}`
      report[key] ??= { help: v.help, views: new Set(), nodes: [] }
      report[key].views.add(`${theme}/${name}`)
      for (const n of v.nodes.slice(0, 3)) if (report[key].nodes.length < 6) report[key].nodes.push(n.target.join(' ') + ' :: ' + (n.failureSummary ?? '').split('\n').slice(0, 2).join(' '))
      if (v.impact === 'serious' || v.impact === 'critical') bad++
    }
  }
}
const flat = Object.fromEntries(Object.entries(report).map(([k, v]) => [k, { ...v, views: [...v.views] }]))
writeFileSync(out + '/a11y.json', JSON.stringify(flat, null, 2))
for (const [k, v] of Object.entries(flat)) console.log(`${k}: ${v.help} [${v.views.join(', ')}]\n   ${v.nodes.join('\n   ')}`)
console.log(JSON.stringify({ ok: bad === 0, violations: Object.keys(flat).length, seriousOrCritical: bad }))
await b.close()
process.exit(bad === 0 ? 0 : 1)
