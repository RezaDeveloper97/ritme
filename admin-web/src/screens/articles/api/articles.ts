'use client';

import { z } from 'zod';

import { createResource, pagedSchema, stringListSchema, translationsSchema } from '@/shared/api';

/** `Article` (admin-api.md §11). */
export const articleSchema = z.object({
  id: z.number(),
  slug: z.string(),
  title: translationsSchema,
  excerpt: translationsSchema,
  body: translationsSchema,
  cycle_phases: stringListSchema,
  /** `user` = the women's library, `companion` = the companion's «یادگیری» blog (goose 00148). */
  audience: z.enum(['user', 'companion']).catch('user'),
  /** Partner phases a companion article fits (empty = any phase). */
  companion_phases: stringListSchema,
  category: z.string().nullable(),
  read_time_minutes: z.number().nullable(),
  image_url: z.string().nullable(),
  image_path: z.string().nullable(),
  cover_url: z.string().nullable(),
  is_published: z.boolean(),
  published_at: z.string().nullable(),
  sort_order: z.number(),
});
export type Article = z.infer<typeof articleSchema>;

const phaseOptionSchema = z.object({ value: z.string(), label: z.string(), legacy: z.boolean().optional() });
export type PhaseOption = z.infer<typeof phaseOptionSchema>;
export type ArticleAudience = Article['audience'];

/** Audience and partner-phase codes; the labels live in messages (`articles.audiences.*`, `articles.partnerPhases.*`). */
const targetOptions = {
  audiences: z.array(z.string()).optional(),
  companion_phases: z.array(z.string()).optional(),
};

export const articlesApi = createResource({
  key: 'articles',
  path: '/articles',
  list: pagedSchema(articleSchema, {}),
  detail: z.object({ article: articleSchema, options: z.object({ phases: z.array(phaseOptionSchema), ...targetOptions }) }),
  options: z.object({
    phases: z.array(phaseOptionSchema),
    ...targetOptions,
    max_image_width: z.number().optional(),
    max_image_kb: z.number().optional(),
  }),
  alsoInvalidate: [['dashboard']],
});
