import { describe, expect, it } from 'vitest';

import type { AlertItem } from '@/entities/alert';
import type { AppNotification } from '@/entities/notification';

import { groupFeed, isWarning } from './feed';

const note = (id: string, createdAt: string, isRead: boolean): AppNotification => ({
  id,
  type: 'info',
  title: `n${id}`,
  body: '',
  actionUrl: null,
  isRead,
  readAt: isRead ? createdAt : null,
  createdAt,
});

const alert = (id: number, level: AlertItem['level'], state: AlertItem['state'], lastAt: string): AlertItem => ({
  id,
  level,
  state,
  title: `a${id}`,
  body: '',
  ctaText: null,
  ctaDeeplink: null,
  evidence: null,
  hitCount: 1,
  dismissible: true,
  lastAt,
  ackedAt: null,
});

describe('groupFeed', () => {
  const notes = [note('1', '2026-12-01T10:00:00', true), note('2', '2026-12-03T10:00:00', false)];
  const alerts = [
    alert(7, 'info', 'active', '2026-12-02T10:00:00'),
    alert(8, 'suggestion', 'acknowledged', '2026-12-04T10:00:00'),
  ];

  it('puts unread rows of both kinds under fresh and read ones under earlier, newest first', () => {
    const g = groupFeed(notes, alerts, 'all');
    expect(g.fresh.map((r) => r.key)).toEqual(['n2', 'a7']);
    expect(g.earlier.map((r) => r.key)).toEqual(['a8', 'n1']);
    expect(g.unread).toBe(2);
  });

  it('an acknowledged alert counts as read (it no longer shows as new)', () => {
    const g = groupFeed([], [alert(9, 'info', 'acknowledged', '2026-12-04T10:00:00')], 'all');
    expect(g.fresh).toEqual([]);
    expect(g.earlier[0]?.read).toBe(true);
    expect(g.unread).toBe(0);
  });

  it('the unread filter drops the read rows', () => {
    const g = groupFeed(notes, alerts, 'unread');
    expect(g.earlier).toEqual([]);
    expect(g.fresh).toHaveLength(2);
  });
});

describe('isWarning', () => {
  it('is urgent and follow-up only', () => {
    expect(isWarning(alert(1, 'urgent', 'active', ''))).toBe(true);
    expect(isWarning(alert(1, 'follow_up', 'active', ''))).toBe(true);
    expect(isWarning(alert(1, 'info', 'active', ''))).toBe(false);
  });
});
