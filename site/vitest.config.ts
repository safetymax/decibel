import { defineConfig } from 'vitest/config';
// fileParallelism off: tests/empty-releases.test.ts swaps src/data/releases.json for a moment.
export default defineConfig({ test: { include: ['src/**/*.test.ts', 'tests/**/*.test.ts'], fileParallelism: false } });
