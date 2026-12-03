import { z } from 'zod';

import type { AppNotification, NotificationList } from '../model/types';

/** A text field the API may send as `null` (NULL column, no translation, `isoOrNil`) — read as ''. */
const text = z
  .string()
  .nullish()
  .transform((v) => v ?? '');

const notificationItemSchema = z
  .object({
    id: z.union([z.string(), z.number()]).transform(String),
    type: text,
    title: text,
    body: text,
    action_url: z.string().nullish().transform((v) => v ?? null),
    is_read: z
      .boolean()
      .nullish()
      .transform((v) => v ?? false),
    read_at: z.string().nullish().transform((v) => v ?? null),
    created_at: text,
  })
  .transform(
    (n): AppNotification => ({
      id: n.id,
      type: n.type,
      title: n.title,
      body: n.body,
      actionUrl: n.action_url,
      isRead: n.is_read,
      readAt: n.read_at,
      createdAt: n.created_at,
    }),
  );

const paginationSchema = z
  .object({
    current_page: z.number().default(1),
    last_page: z.number().default(1),
    per_page: z.number().default(50),
    total: z.number().default(0),
  })
  .prefault({});

/** Boundary parser for GET /home/notifications (CLAUDE.md §10). */
export const notificationListSchema = z
  .object({
    unread_count: z.number().default(0),
    // Row by row: one malformed row is dropped instead of failing the whole list (and the bell).
    items: z
      .array(z.unknown())
      .nullish()
      .transform((rows) =>
        (rows ?? []).flatMap((row) => {
          const parsed = notificationItemSchema.safeParse(row);
          return parsed.success ? [parsed.data] : [];
        }),
      ),
    pagination: paginationSchema,
  })
  .transform(
    (d): NotificationList => ({
      unreadCount: d.unread_count,
      items: d.items,
      pagination: {
        currentPage: d.pagination.current_page,
        lastPage: d.pagination.last_page,
        perPage: d.pagination.per_page,
        total: d.pagination.total,
      },
    }),
  );
