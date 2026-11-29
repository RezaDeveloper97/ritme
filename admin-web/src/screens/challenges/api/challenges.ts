'use client';

import { z } from 'zod';

import { createResource, pagedSchema, stringListSchema, translationsSchema } from '@/shared/api';

/**
 * Who a daily suggestion is for (`challenges.conditions`): life modes, cycle phases (+ `pms`) and the symptoms
 * logged today. An empty list means "any"; `null` means a general suggestion for everyone.
 */
export const conditionsSchema = z
  .object({ modes: stringListSchema, phases: stringListSchema, symptoms: stringListSchema })
  .nullish()
  .transform((v) => v ?? null);
export type ChallengeConditions = NonNullable<z.infer<typeof conditionsSchema>>;

/** `Challenge` — a «پیشنهاد امروز» row (admin-api.md §11). */
export const challengeSchema = z.object({
  id: z.number(),
  title: translationsSchema,
  description: translationsSchema,
  category: z.string().nullable(),
  is_active: z.boolean(),
  sort_order: z.number(),
  conditions: conditionsSchema,
  created_at: z.string().nullish(),
  updated_at: z.string().nullish(),
});
export type Challenge = z.infer<typeof challengeSchema>;

/** A list of codes; tolerates `{value}` objects so a richer server answer still reads. */
const codeListSchema = z.preprocess(
  (value) =>
    Array.isArray(value)
      ? value
          .map((v) => (typeof v === 'string' ? v : v && typeof v === 'object' && 'value' in v ? (v as { value: unknown }).value : null))
          .filter((v): v is string => typeof v === 'string')
      : [],
  z.array(z.string()),
);

/** GET /challenges/options — codes only; the labels live in admin-web messages (fallback: the code). */
export const challengeOptionsSchema = z.object({
  categories: codeListSchema,
  modes: codeListSchema,
  phases: codeListSchema,
  symptoms: codeListSchema,
});
export type ChallengeOptions = z.infer<typeof challengeOptionsSchema>;

export const challengesApi = createResource({
  key: 'challenges',
  path: '/challenges',
  list: pagedSchema(challengeSchema, {
    filters: z.object({ q: z.string(), status: z.string() }).partial().optional(),
  }),
  detail: z.object({ challenge: challengeSchema }),
  options: challengeOptionsSchema,
  alsoInvalidate: [['dashboard']],
});
