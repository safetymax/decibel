import { it, expect } from 'vitest';
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

it('downloads page says No builds yet with empty releases.json', () => {
  const data = 'src/data/releases.json';
  const orig = readFileSync(data, 'utf8');
  const out = mkdtempSync(join(tmpdir(), 'decibel-site-'));
  try {
    writeFileSync(data, '{}');
    execFileSync('pnpm', ['exec', 'astro', 'build', '--outDir', out], { stdio: 'pipe' });
    const html = readFileSync(join(out, 'download/index.html'), 'utf8');
    expect(html).toContain('No builds yet');
  } finally {
    writeFileSync(data, orig);
  }
}, 120000);
