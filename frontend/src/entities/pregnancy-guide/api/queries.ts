'use client';

import { useQuery } from '@tanstack/react-query';
import { z } from 'zod';

import { type ApiEnvelope, apiClient } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import {
  BAG_LISTS,
  type BabyName,
  type BagItem,
  FOOD_CATEGORIES,
  FOOD_VERDICTS,
  NAME_GENDERS,
  NAME_ORIGINS,
  type PregnancyFood,
} from '../model/types';

/** Catalog groups of the pregnancy tools (goose 00147). */
export const GUIDE_GROUPS = { names: 'baby_names', foods: 'pregnancy_foods', bag: 'birth_bag_items' } as const;

export const pregnancyGuideKeys = {
  all: ['pregnancy-guide'] as const,
  group: (group: string, locale: string) => [...pregnancyGuideKeys.all, group, locale] as const,
};

const text = z.string().trim().min(1).nullable().catch(null);
const code = z.string().regex(/^[a-z][a-z0-9_]*$/);

/** `{group, items}` → the rows one schema accepts, in admin order; a malformed row is dropped, never the list. */
function rows<T>(schema: z.ZodType<T>) {
  return z
    .object({ items: z.array(z.unknown()).catch([]) })
    .catch({ items: [] })
    .transform((g): T[] =>
      g.items.flatMap((raw) => {
        const r = schema.safeParse(raw);
        return r.success ? [r.data] : [];
      }),
    );
}

export const babyNamesSchema = rows(
  z
    .object({
      code,
      title: z.string().trim().min(1),
      body: text,
      meta: z.object({
        gender: z.enum(NAME_GENDERS),
        origin: z.string().catch('other'),
      }),
    })
    .transform(
      (r): BabyName => ({
        code: r.code,
        name: r.title,
        meaning: r.body,
        gender: r.meta.gender,
        origin: (NAME_ORIGINS as readonly string[]).includes(r.meta.origin) ? (r.meta.origin as BabyName['origin']) : 'other',
      }),
    ),
);

export const pregnancyFoodsSchema = rows(
  z
    .object({
      code,
      title: z.string().trim().min(1),
      body: text,
      meta: z.object({ verdict: z.enum(FOOD_VERDICTS), category: z.enum(FOOD_CATEGORIES).catch('other') }),
    })
    .transform(
      (r): PregnancyFood => ({ code: r.code, title: r.title, body: r.body, verdict: r.meta.verdict, category: r.meta.category }),
    ),
);

export const bagItemsSchema = rows(
  z
    .object({ code, title: z.string().trim().min(1), meta: z.object({ list: z.enum(BAG_LISTS) }) })
    .transform((r): BagItem => ({ code: r.code, title: r.title, list: r.meta.list })),
);

function useGuideGroup<T>(group: string, locale: string, schema: { parse: (raw: unknown) => T[] }) {
  return useQuery<T[]>({
    queryKey: pregnancyGuideKeys.group(group, locale),
    queryFn: async () => schema.parse((await apiClient.get<ApiEnvelope<unknown>>(`/catalog/${group}`)).data.data),
    enabled: isAuthenticated(),
    staleTime: 30 * 60_000,
    retry: 1,
  });
}

/** «انتخاب اسم» — the names in the request locale. */
export function useBabyNames(locale: string) {
  return useGuideGroup(GUIDE_GROUPS.names, locale, babyNamesSchema);
}

/** «این رو بخورم؟» — the foods in the request locale. */
export function usePregnancyFoods(locale: string) {
  return useGuideGroup(GUIDE_GROUPS.foods, locale, pregnancyFoodsSchema);
}

/** «ساک بیمارستان» — the items in the request locale. */
export function useBirthBagItems(locale: string) {
  return useGuideGroup(GUIDE_GROUPS.bag, locale, bagItemsSchema);
}
