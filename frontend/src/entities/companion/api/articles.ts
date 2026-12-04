'use client';

import { useInfiniteQuery } from '@tanstack/react-query';
import { z } from 'zod';

import { type ApiEnvelope, apiClient, getApiErrorStatus } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import { COMPANION_PHASES, type CompanionArticlesPage } from '../model/companion-side';
import { companionArticleSchema, companionSideKeys } from './companion-side';

/** How many blog articles one page asks for (the server allows up to 30). */
export const COMPANION_ARTICLES_PAGE_SIZE = 12;

const cards = z.array(companionArticleSchema).catch([]);

/** Lenient: an unknown phase reads as `general`, a malformed list as empty. */
export const companionArticlesSchema = z
  .object({
    phase: z.enum(COMPANION_PHASES).catch('general'),
    link_id: z.number().nullable().catch(null).optional(),
    partner_name: z.string().nullable().catch(null).optional(),
    partners: z
      .array(z.object({ link_id: z.number(), partner_name: z.string().nullable().catch(null).optional() }))
      .catch([]),
    for_phase: cards,
    items: cards,
    meta: z
      .object({ current_page: z.number(), last_page: z.number(), total: z.number() })
      .catch({ current_page: 1, last_page: 1, total: 0 }),
  })
  .transform(
    (d): CompanionArticlesPage => ({
      phase: d.phase,
      linkId: d.link_id ?? null,
      partnerName: d.partner_name?.trim() || null,
      partners: d.partners.map((p) => ({ linkId: p.link_id, partnerName: p.partner_name?.trim() || null })),
      forPhase: d.for_phase,
      items: d.items,
      page: d.meta.current_page,
      lastPage: d.meta.last_page,
      total: d.meta.total,
    }),
  );

/**
 * GET /companion/articles — one page of the companion blog for a link (null = the first partner). 403
 * `not_companion_account` for a woman's account. The phase never goes into the request: the server reads it.
 */
export async function fetchCompanionArticles(linkId: number | null, page: number): Promise<CompanionArticlesPage> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/companion/articles', {
    params: { page, per_page: COMPANION_ARTICLES_PAGE_SIZE, ...(linkId != null ? { link_id: linkId } : {}) },
  });
  return companionArticlesSchema.parse(data.data);
}

/** The blog, page by page («بیشتر» appends the next page). */
export function useCompanionArticles(linkId: number | null, enabled = true) {
  return useInfiniteQuery({
    queryKey: companionSideKeys.articles(linkId),
    queryFn: ({ pageParam }) => fetchCompanionArticles(linkId, pageParam),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page < last.lastPage ? last.page + 1 : undefined),
    enabled: enabled && isAuthenticated(),
    staleTime: 5 * 60_000,
    // 403 (not a companion account) and 404 (a link that went away) are answers, not blips.
    retry: (count, error) => ![403, 404].includes(getApiErrorStatus(error) ?? 0) && count < 2,
  });
}
