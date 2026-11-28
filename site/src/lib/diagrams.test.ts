import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const dirs = ['src/components/diagrams', 'src/components/mocks'];
const files = dirs.flatMap((d) => readdirSync(d).filter((f) => f.endsWith('.astro')).map((f) => join(d, f)));

describe('diagrams', () => {
  it('there are diagram files to check', () => expect(files.length).toBeGreaterThanOrEqual(7));
  it('diagrams use no hard-coded colors', () => {
    for (const f of files) {
      const src = readFileSync(f, 'utf8');
      // Allow only hex inside the example profile effect JSON (data shown to the reader, not styling).
      const styled = src.replace(/<pre>[\s\S]*?<\/pre>/g, '');
      expect(styled, f).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
      expect(styled, f).not.toMatch(/rgba?\(/);
      expect(styled, f).not.toMatch(/\b(hsl|oklch)\(/);
    }
  });
  it('no emoji and no em dashes in site sources', () => {
    const all = ['src/pages', 'src/components', 'src/components/diagrams', 'src/components/mocks', 'src/content/faq', 'src/content/host', 'src/layouts']
      .flatMap((d) => readdirSync(d, { withFileTypes: true }).filter((e) => e.isFile()).map((e) => join(d, e.name)));
    for (const f of all) {
      const src = readFileSync(f, 'utf8');
      expect(src, f).not.toMatch(/—/);
      expect(src, f).not.toMatch(/\p{Extended_Pictographic}/u);
    }
  });
});
