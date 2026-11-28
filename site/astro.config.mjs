import { defineConfig } from 'astro/config';
export default defineConfig({
  output: 'static',
  server: { port: 5430, host: '127.0.0.1' },
  build: { inlineStylesheets: 'auto' },
});
