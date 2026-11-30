'use client';

import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { z } from 'zod';

import { api, pagedSchema, translationsSchema } from '@/shared/api';

/** Broadcasts — «اعلان گروهی» (capability `messages`, admin-api.md «Broadcasts»). */

export const AUDIENCES = ['all', 'segment', 'mobiles'] as const;
export type Audience = (typeof AUDIENCES)[number];

/** A queued or sending broadcast is still moving: the list keeps polling while one is on the page. */
export const isRunning = (status: string) => status === 'queued' || status === 'sending';

const broadcastSchema = z.object({
  id: z.number(),
  title: translationsSchema,
  body: translationsSchema,
  action_url: z.string().nullable(),
  audience: z.string(),
  segment: z.object({ id: z.number(), name: z.string() }).nullable(),
  requested: z.number().nullable(),
  status: z.string(),
  recipients: z.number(),
  created_by: z.object({ id: z.number(), name: z.string().nullable() }).nullable(),
  started_at: z.string().nullable(),
  finished_at: z.string().nullable(),
  created_at: z.string().nullable(),
});
export type Broadcast = z.infer<typeof broadcastSchema>;

const previewSchema = z.object({
  audience: z.string(),
  recipients: z.number().nullable(),
  push_reach: z.number().nullable(),
  suppressed: z.boolean(),
  requested: z.number().optional(),
  unmatched: z.number().optional(),
  unmatched_mobiles: z.array(z.string()).nullable().optional(),
});
export type BroadcastPreview = z.infer<typeof previewSchema>;

export interface AudienceInput {
  audience: Audience;
  segment_id?: number;
  mobiles?: string[];
}

export interface BroadcastInput extends AudienceInput {
  title: Record<string, string>;
  body: Record<string, string>;
  action_url: string | null;
}

export const broadcastKeys = {
  all: ['broadcasts'] as const,
  list: (query: Record<string, string | number>) => [...broadcastKeys.all, 'list', query] as const,
};

const listSchema = pagedSchema(broadcastSchema, {});

export function useBroadcasts(query: Record<string, string | number>) {
  return useQuery({
    queryKey: broadcastKeys.list(query),
    queryFn: ({ signal }) => api.get('/broadcasts', { query, schema: listSchema, signal }),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (q.state.data?.items.some((b) => isRunning(b.status)) ? 3000 : false),
  });
}

export function usePreviewBroadcast() {
  return useMutation({
    mutationFn: (input: AudienceInput) => api.post('/broadcasts/preview', input, { schema: previewSchema }),
  });
}

export function useSendBroadcast() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: BroadcastInput) => api.post('/broadcasts', input, { schema: broadcastSchema }),
    onSuccess: () => client.invalidateQueries({ queryKey: broadcastKeys.all }),
  });
}
