import { describe, expect, it } from 'vitest';

import { notificationListSchema } from './schema';

const row = (over: Record<string, unknown> = {}) => ({
  id: 7,
  type: 'broadcast',
  title: 'عنوان',
  body: 'متن',
  action_url: null,
  is_read: false,
  read_at: null,
  created_at: '2026-12-01T10:00:00Z',
  ...over,
});

describe('notificationListSchema', () => {
  it('reads a null body, title and created_at as empty text instead of failing the list', () => {
    const out = notificationListSchema.parse({
      unread_count: 2,
      items: [row({ body: null }), row({ id: 8, title: null, created_at: null })],
    });
    expect(out.unreadCount).toBe(2);
    expect(out.items).toHaveLength(2);
    expect(out.items[0]).toMatchObject({ id: '7', body: '', title: 'عنوان' });
    expect(out.items[1]).toMatchObject({ id: '8', title: '', createdAt: '', body: 'متن' });
  });

  it('drops a malformed row and keeps the rest', () => {
    const out = notificationListSchema.parse({
      unread_count: 1,
      items: [row(), { title: 'no id' }, row({ id: 'abc', body: 42 })],
    });
    expect(out.unreadCount).toBe(1);
    expect(out.items.map((n) => n.id)).toEqual(['7']);
  });

  it('keeps defaults for a missing or null items array', () => {
    expect(notificationListSchema.parse({}).items).toEqual([]);
    expect(notificationListSchema.parse({ items: null }).items).toEqual([]);
    expect(notificationListSchema.parse({ items: [row({ is_read: null })] }).items[0]?.isRead).toBe(false);
  });
});
