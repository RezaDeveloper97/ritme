import { useQuery } from '@tanstack/react-query';
import { z } from 'zod';

import { type ApiEnvelope, apiClient } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import { PMS_SCREEN_KINDS, type PmsScreenItem } from '../model/pms-screen';
import { conditionKeys } from './keys';

/** Catalog group of the screening items (goose 00147). */
export const PMS_SCREEN_GROUP = 'pms_screen_items';

const itemSchema = z.object({
  code: z.string().min(1),
  title: z.string().trim().min(1),
  meta: z.object({ kind: z.enum(PMS_SCREEN_KINDS) }),
});

/** `GET /catalog/pms_screen_items` → the items in admin order; a row without copy or a known kind is dropped. */
export const pmsScreenItemsSchema = z
  .object({ items: z.array(z.unknown()).catch([]) })
  .catch({ items: [] })
  .transform((g): PmsScreenItem[] =>
    g.items.flatMap((raw) => {
      const r = itemSchema.safeParse(raw);
      return r.success ? [{ code: r.data.code, title: r.data.title, kind: r.data.meta.kind }] : [];
    }),
  );

/** The screening items in the request locale (content, not health data). */
export function usePmsScreenItems(locale: string) {
  return useQuery<PmsScreenItem[]>({
    queryKey: conditionKeys.catalog(PMS_SCREEN_GROUP, locale),
    queryFn: async () =>
      pmsScreenItemsSchema.parse((await apiClient.get<ApiEnvelope<unknown>>(`/catalog/${PMS_SCREEN_GROUP}`)).data.data),
    enabled: isAuthenticated(),
    staleTime: 10 * 60_000,
    retry: 1,
  });
}
