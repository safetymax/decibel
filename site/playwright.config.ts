import { defineConfig } from '@playwright/test';
export default defineConfig({
  testDir: 'tests',
  testMatch: '*.spec.mjs',
  use: { baseURL: 'http://127.0.0.1:5430' },
  webServer: { command: 'pnpm exec astro preview --port 5430 --host 127.0.0.1', url: 'http://127.0.0.1:5430', reuseExistingServer: true },
});
