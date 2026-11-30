'use client';

import { useQuery } from '@tanstack/react-query';

import { type ApiEnvelope, apiClient } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import type { UserMode } from '../model/types';
import { userModeSchema } from './schema';

/**
 * Query-key factory for messages (CLAUDE.md §8). Every message the app shows comes from the message engine's feed
 * (`./feed`, under `all`); the legacy `/messages/daily` bundle is retired (D-216).
 */
export const messageKeys = {
  all: ['message'] as const,
  mode: () => [...messageKeys.all, 'mode'] as const,
};

/** GET /messages/mode — the user's current mode and subscription flags. */
export async function fetchUserMode(): Promise<UserMode> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/messages/mode');
  return userModeSchema.parse(data.data);
}

/** Reads the current mode (§8 — server state stays in TanStack Query). */
export function useUserMode() {
  return useQuery({
    queryKey: messageKeys.mode(),
    queryFn: fetchUserMode,
    enabled: isAuthenticated(),
    staleTime: 5 * 60_000,
    retry: false,
  });
}
