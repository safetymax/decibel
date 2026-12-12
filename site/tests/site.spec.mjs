import { test, expect } from '@playwright/test';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const pages = ['/', '/how-it-works', '/get-started', '/download', '/host', '/faq', '/impressum', '/datenschutz',
  '/press', '/compare', '/404.html', '/developers/', '/developers/protocol/', '/developers/webhooks/',
  '/developers/app-reference/', '/developers/bots/', '/developers/apps/', '/developers/cookbook/', '/developers/official/'];

for (const p of pages) {
  test(`no horizontal scroll at 360px: ${p}`, async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 });
    await page.goto(p);
    const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(over).toBeLessThanOrEqual(0);
  });
  test(`reduced motion shows final state: ${p}`, async ({ browser }) => {
    const ctx = await browser.newContext({ reducedMotion: 'reduce' });
    const page = await ctx.newPage();
    await page.goto(p);
    const ops = await page.$$eval('[data-step]', (els) => els.map((e) => getComputedStyle(e).opacity + '|' + getComputedStyle(e).animationName));
    for (const o of ops) expect(o).toBe('1|none');
    await ctx.close();
  });
  test(`has a title, one h1 and no failed requests: ${p}`, async ({ page }) => {
    const bad = [];
    page.on('requestfailed', (r) => bad.push(r.url()));
    page.on('response', (r) => { if (r.status() >= 400) bad.push(r.url()); });
    const external = [];
    page.on('request', (r) => { if (new URL(r.url()).origin !== 'http://127.0.0.1:5430') external.push(r.url()); });
    await page.goto(p);
    await expect(page.locator('h1')).toHaveCount(1);
    expect(await page.title()).toMatch(/Decibel/);
    expect(bad).toEqual([]);
    expect(external).toEqual([]);
  });
}

test('steps reveal quickly in order (short fade, 120ms stagger)', async ({ page }) => {
  await page.goto('/how-it-works');
  const delays = await page.$$eval('.fig[data-steps]', (figs) => figs.map((f) => [...f.querySelectorAll('[data-step]')].map((e) => Number(e.style.getPropertyValue('--n')))));
  for (const d of delays) for (let i = 1; i < d.length; i++) expect(d[i]).toBeGreaterThan(d[i - 1]);
  // Arm the figures the way the page script does, then read the computed timing of the second step.
  const t = await page.evaluate(() => {
    const f = document.querySelector('.fig[data-steps]'); f.classList.add('armed', 'play')
    const s = f.querySelectorAll('[data-step]')[1]; const cs = getComputedStyle(s)
    return { dur: cs.animationDuration, delay: cs.animationDelay }
  });
  expect(t.dur).toBe('0.28s');
  expect(t.delay).toBe('0.12s');
});

test('theme toggle sets data-theme and remembers it', async ({ page }) => {
  await page.goto('/');
  await page.click('#theme-toggle');
  const t = await page.evaluate(() => document.documentElement.dataset.theme);
  expect(['light', 'dark']).toContain(t);
  await page.reload();
  expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe(t);
});

test('built pages and scripts reference no external resources', async ({ page }) => {
  const walk = (d) => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? walk(p) : [p]; });
  const files = walk('dist').filter((f) => /\.(html|css|js)$/.test(f));
  expect(files.length).toBeGreaterThan(5);
  for (const f of files) {
    let src = readFileSync(f, 'utf8');
    // Inspect attributes and executable content, excluding text examples in developer docs,
    // ordinary outbound links and the first-party share card read by social crawlers.
    if (f.endsWith('.html')) src = await page.evaluate((html) => {
      const doc = new DOMParser().parseFromString(html, 'text/html');
      const values = [];
      for (const el of doc.querySelectorAll('*')) {
        if (el.matches('script,style')) values.push(el.textContent);
        for (const { name, value } of el.attributes) {
          if (el.matches('a') && name === 'href') continue;
          if (el.matches('meta[property="og:image"]') && name === 'content' && value === 'https://decibelchat.de/og.png') continue;
          if (el.matches('#hero-dl') && ['data-windows', 'data-linux'].includes(name)
              && value.startsWith('https://github.com/safetymax/decibel-releases/releases/download/')) continue;
          if (name.startsWith('xmlns') && value.startsWith('http://www.w3.org/')) continue;
          values.push(value);
        }
      }
      return values.join('\n');
    }, src);
    const urls = src.match(/https?:\/\/[^\s"'<)]+/g) ?? [];
    expect(urls, f).toEqual([]);
  }
});

test('nav lists every page', async ({ page }) => {
  await page.goto('/');
  const names = await page.$$eval('header nav a', (a) => a.map((x) => x.textContent.trim()));
  expect(names).toEqual(['How it works', 'Host', 'Developers', 'FAQ']);
  await expect(page.locator('header a.nav-dl')).toHaveAttribute('href', '/download');
  const foot = await page.$$eval('footer a', (a) => a.map((x) => x.getAttribute('href')));
  for (const h of ['/impressum', '/datenschutz', '/get-started', '/faq#ai', '/press', '/compare', '/developers/']) expect(foot).toContain(h);
});

for (const width of [320, 390, 768, 1440]) {
  test(`Poster artwork and navigation fit at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto('/');
    await page.evaluate(() => document.fonts.ready);
    const rosie = page.locator('#hero-title img');
    await expect(rosie).toBeVisible();
    expect(await rosie.evaluate(img => img.naturalWidth)).toBeGreaterThan(0);
    const box = await rosie.boundingBox();
    const header = await page.locator('header').boundingBox();
    expect(box.x + box.width).toBeLessThanOrEqual(width);
    expect(box.y).toBeGreaterThanOrEqual(header.y + header.height);
    const controls = await page.locator('header a:visible, header button:visible').evaluateAll(nodes =>
      nodes.map(node => node.getBoundingClientRect().toJSON()));
    for (const [i, a] of controls.entries()) {
      for (const b of controls.slice(i + 1)) {
        expect(a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top).toBe(true);
      }
    }
  });
}

test('phone visitors can copy the desktop download page', async ({ browser }) => {
  const page = await browser.newPage({ userAgent: 'Mozilla/5.0 (iPhone) Mobile Safari', viewport: { width: 390, height: 844 },
    permissions: ['clipboard-read', 'clipboard-write'] });
  await page.goto('/');
  await expect(page.locator('#hero-dl')).toBeHidden();
  await page.getByRole('button', { name: 'Copy desktop link' }).click();
  await expect(page.locator('#hero-copy-status')).toContainText('Link copied');
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(new URL('/download', page.url()).href);
  await page.close();
});

for (const os of ['Windows', 'Linux']) {
  test(`desktop CTA points directly to the advertised ${os} installer`, async ({ browser }) => {
    const page = await browser.newPage({ userAgent: 'Mozilla/5.0 (' + os + ')' });
    await page.goto('/');
    const link = page.locator('#hero-dl');
    const url = await link.getAttribute('data-' + os.toLowerCase());
    if (url) {
      expect(url.startsWith('https://github.com/safetymax/decibel-releases/releases/download/')).toBe(true);
      await expect(link).toHaveText('Download for ' + os);
    }
    await expect(link).toHaveAttribute('href', url || '/download');
    await page.close();
  });
}
