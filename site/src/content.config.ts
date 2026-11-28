import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { z } from 'astro/zod';

const host = defineCollection({
  loader: glob({ pattern: '*.md', base: './src/content/host' }),
  schema: z.object({ title: z.string(), order: z.number(), id: z.string() }),
});
const faq = defineCollection({
  loader: glob({ pattern: '*.md', base: './src/content/faq' }),
  schema: z.object({ question: z.string(), order: z.number(), group: z.string() }),
});
const dev = defineCollection({
  loader: glob({ pattern: '*.md', base: './src/content/dev' }),
  schema: z.object({ title: z.string(), nav: z.string(), order: z.number(), summary: z.string() }),
});
export const collections = { host, faq, dev };
