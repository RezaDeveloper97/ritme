'use client';

import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

import { type ApiEnvelope, apiClient } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import type { AnalysisRangeKey, AnalysisSummary } from '../model/types';
import { analysisKeys } from './keys';
import { analysisSummarySchema } from './schema';

/*
 * Reads for `/api/v1/analysis/*` (Go only, B-N3-07). Disabled until a token
 * exists. The texts inside come rendered in the request language
 * (`Accept-Language` from the shared client). Never log what these return (§11).
 */

/** GET /analysis/summary?range= — the hub. */
export async function fetchAnalysisSummary(range: AnalysisRangeKey): Promise<AnalysisSummary> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/analysis/summary', { params: { range } });
  return analysisSummarySchema.parse(data.data);
}

const SUMMARY_STALE_MS = 60_000;

/**
 * The hub for `range`. The previous range's data stays on screen while the new
 * one loads (`isPlaceholderData`), so the range tabs never flash a skeleton.
 */
export function useAnalysisSummary(range: AnalysisRangeKey, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: analysisKeys.summary(range),
    queryFn: () => fetchAnalysisSummary(range),
    enabled: isAuthenticated() && options.enabled !== false,
    placeholderData: keepPreviousData,
    staleTime: SUMMARY_STALE_MS,
    retry: false,
  });
}

/**
 * Starts the hub read for `range` before the hub itself mounts, so `/analysis` doesn't wait for the life-stage
 * read and only then ask for the summary (two round-trips in a row). The hub's own {@link useAnalysisSummary}
 * then finds the request in flight or done under the same key. A fresh cached copy is not fetched again.
 */
export function usePrefetchAnalysisSummary(range: AnalysisRangeKey, enabled: boolean): void {
  const queryClient = useQueryClient();
  useEffect(() => {
    if (!enabled || !isAuthenticated()) return;
    void queryClient.prefetchQuery({
      queryKey: analysisKeys.summary(range),
      queryFn: () => fetchAnalysisSummary(range),
      staleTime: SUMMARY_STALE_MS,
      retry: false,
    });
  }, [queryClient, range, enabled]);
}
