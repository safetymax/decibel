// Run from the repository root after installing the workspace dependencies.
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
const { chromium } = createRequire(new URL('../../client/package.json',import.meta.url))('playwright')
const browser = await chromium.launch()
try {
  const page = await browser.newPage({viewport:{width:1200,height:630}})
  await page.goto(new URL('../../brand/github/banner.html',import.meta.url).href)
  const ready = await page.evaluate(async () => {
    await document.fonts.ready
    return [...document.images].every(i => i.naturalWidth) && [...document.fonts].every(f => f.status === 'loaded')
  })
  if (!ready) throw new Error('Missing local social preview assets')
  await page.screenshot({path:fileURLToPath(new URL('../../site/public/og.png',import.meta.url))})
  // Wide README banner for both GitHub repos (shown at 820 px, rendered at 2x).
  await page.setViewportSize({width:1640,height:560})
  await page.goto(new URL('../../brand/github/readme-banner.html',import.meta.url).href)
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({path:fileURLToPath(new URL('../../.github/assets/banner.png',import.meta.url))})
} finally { await browser.close() }
