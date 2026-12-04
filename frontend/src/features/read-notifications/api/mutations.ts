'use client';

import { type QueryClient, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from '@/shared/api';
import { type NotificationList, notificationKeys } from '@/entities/notification';

/**
 * Marking notifications as read (CLAUDE.md §8.1). Both mutations invalidate
 * through the entity's key factory so the list and unread count refetch —
 * never hand-written key arrays.
 *
 * Privacy (§11): only the opaque notification id crosses the wire; nothing
 * here is logged.
 */

/**
 * Optimistic read: the row fades and the bell drops at once instead of after the refetch (a tap that changed
 * nothing on screen read as "it did not work"). The caller's `onSettled` invalidation corrects any drift.
 */
async function markLocally(queryClient: QueryClient, isTarget: (id: string) => boolean): Promise<void> {
  await queryClient.cancelQueries({ queryKey: notificationKeys.all });
  const now = new Date().toISOString();
  queryClient.setQueriesData<NotificationList>({ queryKey: notificationKeys.all }, (list) => {
    if (!list) return list;
    let changed = 0;
    const items = list.items.map((n) => {
      if (n.isRead || !isTarget(n.id)) return n;
      changed++;
      return { ...n, isRead: true, readAt: now };
    });
    return { ...list, items, unreadCount: Math.max(0, list.unreadCount - changed) };
  });
}

/** POST /home/notifications/{id}/read — marks a single notification read. */
export function useMarkNotificationRead() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, string>({
    mutationFn: async (id) => {
      await apiClient.post(`/home/notifications/${id}/read`);
    },
    onMutate: (id) => markLocally(queryClient, (n) => n === id),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: notificationKeys.all });
    },
  });
}

/** POST /home/notifications/read-all — marks every notification read. */
export function useMarkAllNotificationsRead() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, void>({
    mutationFn: async () => {
      await apiClient.post('/home/notifications/read-all');
    },
    onMutate: () => markLocally(queryClient, () => true),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: notificationKeys.all });
    },
  });
}
