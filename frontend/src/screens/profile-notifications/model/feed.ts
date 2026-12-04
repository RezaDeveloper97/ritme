import type { AlertItem, AlertLevel } from '@/entities/alert';
import type { AppNotification } from '@/entities/notification';

// The sheet shows two kinds of item in one list: in-app notifications and the calm health alerts (suggestion /
// info). Warnings (urgent / follow-up) keep their own cards above the list and are never folded in here.

export const WARNING_LEVELS: readonly AlertLevel[] = ['urgent', 'follow_up'];

export const isWarning = (a: AlertItem): boolean => WARNING_LEVELS.includes(a.level);

/** An alert counts as read once acknowledged (or noted for a visit): it stays open until it resolves. */
export const isAlertRead = (a: AlertItem): boolean => a.state !== 'active';

export type FeedFilter = 'all' | 'unread';

export interface FeedRow {
  /** Stable across both kinds: `n<id>` for a notification, `a<id>` for an alert (also the autopilot key). */
  key: string;
  kind: 'notification' | 'alert';
  id: string;
  title: string;
  body: string;
  /** ISO timestamp the row is dated and sorted by; '' when the API sent none. */
  at: string;
  read: boolean;
  level: AlertLevel | null;
  ctaText: string | null;
  ctaDeeplink: string | null;
}

const fromNotification = (n: AppNotification): FeedRow => ({
  key: `n${n.id}`,
  kind: 'notification',
  id: n.id,
  title: n.title,
  body: n.body,
  at: n.createdAt,
  read: n.isRead,
  level: null,
  ctaText: null,
  ctaDeeplink: null,
});

const fromAlert = (a: AlertItem): FeedRow => ({
  key: `a${a.id}`,
  kind: 'alert',
  id: String(a.id),
  title: a.title,
  body: a.body,
  at: a.lastAt ?? '',
  read: isAlertRead(a),
  level: a.level,
  ctaText: a.ctaText,
  ctaDeeplink: a.ctaDeeplink,
});

const newestFirst = (a: FeedRow, b: FeedRow) => b.at.localeCompare(a.at);

export interface FeedGroups {
  /** Not read yet, newest first. */
  fresh: FeedRow[];
  /** Already read, newest first — rendered faded. Empty under the `unread` filter. */
  earlier: FeedRow[];
  /** Unread rows across both kinds (the filter tab's count). */
  unread: number;
}

/** Splits notifications and calm alerts into «تازه» (unread) and «قبلی‌تر» (read). */
export function groupFeed(notifications: AppNotification[], announcements: AlertItem[], filter: FeedFilter): FeedGroups {
  const rows = [...notifications.map(fromNotification), ...announcements.map(fromAlert)];
  const fresh = rows.filter((r) => !r.read).sort(newestFirst);
  const earlier = filter === 'unread' ? [] : rows.filter((r) => r.read).sort(newestFirst);
  return { fresh, earlier, unread: fresh.length };
}
