'use client';

import { useQuery } from '@tanstack/react-query';

import { type ApiEnvelope, apiClient } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import { type NotificationSettings, settingsSchema } from '../model/settings';

/** Query-key factory (CLAUDE.md §8). */
export const notificationSettingsKeys = {
  all: ['notification-settings'] as const,
};

export const NOTIFICATION_SETTINGS_PATH = '/profile/notification-settings';

/** GET /profile/notification-settings — defaults when the user never saved. */
export function useNotificationSettings() {
  return useQuery({
    queryKey: notificationSettingsKeys.all,
    queryFn: async (): Promise<NotificationSettings> => {
      const { data } = await apiClient.get<ApiEnvelope<unknown>>(NOTIFICATION_SETTINGS_PATH);
      return settingsSchema.parse(data.data);
    },
    enabled: isAuthenticated(),
    staleTime: 5 * 60_000,
    retry: 1,
  });
}
