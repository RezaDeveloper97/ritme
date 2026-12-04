'use client';

import { useQuery } from '@tanstack/react-query';
import { z } from 'zod';

import { type ApiEnvelope, apiClient } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import { SUPPLEMENT_TEMPLATE_GROUP, type SupplementTemplate } from '../model/supplement-template';
import { DAY_EVERY_MAX, DOSE_UNITS, MEALS } from '../model/types';
import { careKeys } from './keys';

const text = z.string().trim().min(1).nullable().catch(null);

const templateRaw = z.object({
  code: z.string().regex(/^[a-z][a-z0-9_]*$/),
  title: z.string().trim().min(1),
  body: text,
  meta: z.object({
    unit: z.enum(DOSE_UNITS).catch('pill'),
    amount: z.number().positive().max(20).catch(1),
    time: z
      .string()
      .regex(/^([01]\d|2[0-3]):[0-5]\d$/)
      .catch('09:00'),
    meal: z.enum(MEALS).nullable().catch(null),
    every: z.number().int().min(1).catch(1),
    period: z.enum(['day', 'week']).catch('day'),
    note: text.optional(),
  }),
});

/** `GET /catalog/supplement_templates` → templates in admin order; a malformed row is dropped. */
export const supplementTemplatesSchema = z
  .object({ items: z.array(z.unknown()).catch([]) })
  .catch({ items: [] })
  .transform((g): SupplementTemplate[] =>
    g.items.flatMap((raw) => {
      const r = templateRaw.safeParse(raw);
      if (!r.success) return [];
      const { code, title, body, meta } = r.data;
      const everyDays = meta.period === 'week' ? meta.every * 7 : meta.every;
      if (everyDays > DAY_EVERY_MAX) return [];
      return [
        {
          code,
          title,
          why: body,
          note: meta.note ?? null,
          unit: meta.unit,
          amount: meta.amount,
          time: meta.time,
          meal: meta.meal,
          everyDays,
        },
      ];
    }),
  );

/**
 * The templates for one life mode (`audience`; null = every template), in the request locale. Content, not health
 * data: the mode only filters which templates come back.
 */
export function useSupplementTemplates(audience: string | null, locale: string, enabled = true) {
  return useQuery<SupplementTemplate[]>({
    queryKey: [...careKeys.all, 'supplement-templates', audience ?? 'all', locale] as const,
    queryFn: async () => {
      const { data } = await apiClient.get<ApiEnvelope<unknown>>(`/catalog/${SUPPLEMENT_TEMPLATE_GROUP}`, {
        params: audience ? { audience } : undefined,
      });
      return supplementTemplatesSchema.parse(data.data);
    },
    enabled: enabled && isAuthenticated(),
    staleTime: 10 * 60_000,
    retry: 1,
  });
}
