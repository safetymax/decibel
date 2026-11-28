// Usage: node tests/screenshots.mjs   (preview must run on 5430)
import { chromium } from '@playwright/test';
const pages = { home: '/', 'how-it-works': '/how-it-works', 'get-started': '/get-started', download: '/download', host: '/host', faq: '/faq' };
const b = await chromium.launch();
for (const [w, width] of [['desktop', 1280], ['mobile', 360]]) {
  for (const scheme of ['dark', 'light']) {
    const ctx = await b.newContext({ viewport: { width, height: 900 }, reducedMotion: 'reduce', colorScheme: scheme });
    const p = await ctx.newPage();
    for (const [name, path] of Object.entries(pages)) {
      if (scheme === 'light' && name !== 'home') continue;
      await p.goto('http://127.0.0.1:5430' + path);
      if (name === 'faq') await p.$$eval('details', (d) => d.slice(0, 2).forEach((x) => (x.open = true)));
      await p.screenshot({ path: `screenshots/${name}-${w}${scheme === 'light' ? '-light' : ''}.png`, fullPage: true });
    }
    await ctx.close();
  }
}
await b.close();
