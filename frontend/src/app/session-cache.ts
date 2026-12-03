import type { QueryClient } from '@tanstack/react-query';

import { onSessionEnd } from '@/shared/session';

/**
 * Drop every cached query and mutation when the session ends, whichever path
 * ended it: logout, account deletion, or a trusted 401 / SessionGuard sign-out
 * (`clearAuthToken`). The sign-in screen is a client-side navigation, so the
 * same QueryClient lives on; without this the next account signing in on the
 * device would see the previous one's cycle, profile and life stage.
 * Returns the unregister function (an effect cleanup).
 */
export function clearCacheOnSessionEnd(queryClient: QueryClient): () => void {
  return onSessionEnd(() => queryClient.clear());
}
