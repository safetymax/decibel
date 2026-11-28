import { test, expect } from '@playwright/test';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const pages = ['/', '/how-it-works', '/get-started', '/download', '/host', '/faq', '/impressum', '/datenschutz'];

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
    page.on('request', (r) => { if (!r.url().startsWith('http://127.0.0.1:5430')) external.push(r.url()); });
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

test('built output has no external URLs (download links to the GitHub releases are allowed)', () => {
  const walk = (d) => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? walk(p) : [p]; });
  const files = walk('dist').filter((f) => /\.(html|css|js)$/.test(f));
  expect(files.length).toBeGreaterThan(5);
  for (const f of files) {
    const src = readFileSync(f, 'utf8').replace(/xmlns(:\w+)?="https?:\/\/[^"]*"/g, '');
    const urls = (src.match(/https?:\/\/[^\s"'<)]+/g) ?? []).filter((u) => !u.startsWith('http://www.w3.org/') && !u.startsWith('http://127.0.0.1:5420') && !u.startsWith('https://github.com/safetymax/decibel-releases/'));
    expect(urls, f).toEqual([]);
  }
});

test('nav lists every page', async ({ page }) => {
  await page.goto('/');
  const names = await page.$$eval('header nav a', (a) => a.map((x) => x.textContent.trim()));
  expect(names).toEqual(['How it works', 'Host', 'FAQ']);
  await expect(page.locator('header a.nav-dl')).toHaveAttribute('href', '/download');
  const foot = await page.$$eval('footer a', (a) => a.map((x) => x.getAttribute('href')));
  for (const h of ['/impressum', '/datenschutz', '/get-started', '/faq#ai']) expect(foot).toContain(h);
});
