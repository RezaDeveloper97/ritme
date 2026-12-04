'use client';

import clsx from 'clsx';

import { useLocale, useTranslations } from 'next-intl';
import { type ReactNode, useState } from 'react';

import { type AlertItem, type AlertLevel, type AlertListState, groupByLevel, useAlertAction, useAlerts } from '@/entities/alert';
import { feedLinkTarget } from '@/entities/message';
import { useNotifications } from '@/entities/notification';
import { useMarkAllNotificationsRead, useMarkNotificationRead } from '@/features/read-notifications';
import { Link, type Locale } from '@/shared/i18n';
import { diffInDays, formatLongDate, today } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import { Icon, IconCircle, type IconName, SegmentedTabs, type Tone } from '@/shared/ui';

import { type FeedFilter, type FeedRow, groupFeed, isWarning } from '../model/feed';
import { AlertCard } from './AlertCard';
import './notif.css';

// Layout after the Mobbin pass (Todoist / Deel / monday inbox, Whatnot «New · Earlier», Rover «Mark all as read»):
//   [ همه | خوانده‌نشده (n) ]                       ← filter
//   n مورد خوانده‌نشده              ✓✓ همه را خواندم  ← summary + bulk action
//   هشدارهای سلامت   — warning cards, accent stripe on the start edge, explicit «دیدم، ممنون»
//   تازه             — unread rows: tinted, bold, dot; a tap marks one read
//   قبلی‌تر           — read rows: faded, ✓✓ «خوانده شد»
//   هشدارهای قبلی ▾  — folded alert history

type T = ReturnType<typeof useTranslations<'notifications'>>;

/** The calm alert levels keep their accent in the list; a notification is brand violet. */
const ROW_LOOK: Record<'notification' | Exclude<AlertLevel, 'urgent' | 'follow_up'>, { icon: IconName; tone: Tone }> = {
  notification: { icon: 'bellPlain', tone: 'brand' },
  suggestion: { icon: 'sparkle', tone: 'brand' },
  info: { icon: 'info', tone: 'data' },
};

const lookOf = (row: FeedRow) =>
  row.level === 'suggestion' || row.level === 'info' ? ROW_LOOK[row.level] : ROW_LOOK.notification;

function useTimeLabel(t: T) {
  const loc = useLocale() as Locale;
  // The sheet never shows a raw ISO timestamp: near dates are calm relative labels, older ones full dates (§7).
  return (iso: string) => {
    if (!iso) return '';
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return '';
    const days = diffInDays(today(), date);
    if (days <= 0) return t('time.today');
    if (days === 1) return t('time.yesterday');
    if (days < 7) return t('time.daysAgo', { days });
    return formatLongDate(date, loc);
  };
}

// ── One row of the list ──────────────────────────────────────
// Unread: tinted surface, bold title, a dot at the end; the main area is a button that marks it read.
// Read: faded, regular weight, a ✓✓ «خوانده شد» tick. A CTA link sits outside the button (no nested controls).
function FeedRowItem({ row, time, onRead, busy, t }: { row: FeedRow; time: string; onRead: () => void; busy: boolean; t: T }) {
  const look = lookOf(row);
  const cta = feedLinkTarget(row.ctaDeeplink);
  const ctaHref = cta?.kind === 'route' && row.ctaText ? cta.path : null;

  const content = (
    <>
      <IconCircle icon={look.icon} tone={look.tone} size="sm" className="notif-row-icon" />
      <span className="notif-body">
        <span className="notif-row-head">
          <span className="notif-row-t">{row.title}</span>
          {time ? <span className="notif-row-time">{time}</span> : null}
        </span>
        {row.body ? <span className="notif-row-b">{row.body}</span> : null}
        {row.read ? (
          <span className="notif-read-tick">
            <Icon name="checkCheck" size={14} strokeWidth={2.2} />
            {t('row.read')}
          </span>
        ) : null}
      </span>
      {row.read ? null : <span aria-hidden className="notif-dot" />}
    </>
  );

  return (
    <li className={clsx('notif-row', row.read ? 'is-read' : 'is-unread')}>
      {row.read ? (
        <div className="notif-row-main">{content}</div>
      ) : (
        <button
          type="button"
          className="notif-row-main"
          onClick={onRead}
          disabled={busy}
          aria-label={t('row.markRead', { title: row.title })}
          {...pilot(`notifications.read:${row.key}`)}
        >
          {content}
        </button>
      )}
      {ctaHref && row.ctaText ? (
        <Link href={ctaHref} className="notif-row-cta">
          {row.ctaText}
          <Icon name="chevronLeft" size={14} className="notif-row-cta-chev" />
        </Link>
      ) : null}
    </li>
  );
}

function FeedGroup({ title, rows, children }: { title: string; rows: FeedRow[]; children: (row: FeedRow) => ReactNode }) {
  if (rows.length === 0) return null;
  return (
    <section className="notif-group" aria-label={title}>
      <h3 className="notif-group-t">{title}</h3>
      <ul className="notif-list">{rows.map(children)}</ul>
    </section>
  );
}

// ── Health alerts ─────────────────────────────────────────────
function AlertCards({ items, history }: { items: AlertItem[]; history: boolean }) {
  const t = useTranslations('alerts');
  return (
    <div className={clsx('notif-alerts', history && 'is-history')}>
      {groupByLevel(items).flatMap((section) =>
        section.items.map((alert) => <AlertCard key={alert.id} alert={alert} history={history} t={t} />),
      )}
    </div>
  );
}

function LoadMoreAlerts({ state }: { state: AlertListState }) {
  const t = useTranslations('alerts');
  const query = useAlerts(state);
  if (!query.hasNextPage) return null;
  return (
    <button type="button" className="notif-alerts-more" onClick={() => void query.fetchNextPage()} disabled={query.isFetchingNextPage}>
      {t('loadMore')}
    </button>
  );
}

function AlertHistoryList() {
  const t = useTranslations('alerts');
  const query = useAlerts('history');
  const items = query.data?.pages.flatMap((p) => p.items) ?? [];
  if (query.isPending) return null;
  if (items.length === 0) return <p className="notif-alerts-empty">{t('empty.history')}</p>;
  return (
    <>
      <AlertCards items={items} history />
      <LoadMoreAlerts state="history" />
    </>
  );
}

/** Past (acknowledged / dismissed) alerts, folded until asked for so the sheet opens with one request less. */
function AlertHistory() {
  const t = useTranslations('notifications');
  const [open, setOpen] = useState(false);
  return (
    <section className="notif-group notif-history" aria-label={t('sections.history')}>
      <button type="button" className="notif-history-toggle" aria-expanded={open} onClick={() => setOpen((v) => !v)} {...pilot('notifications.history')}>
        <Icon name="history" size={16} />
        {t('sections.history')}
        <Icon name="chevronDown" size={16} className="notif-history-chev" />
      </button>
      {open ? <AlertHistoryList /> : null}
    </section>
  );
}

function EmptyState({ icon, title, body }: { icon: IconName; title: string; body: string }) {
  return (
    <div className="notif-empty">
      <span className="notif-empty-icon">
        <Icon name={icon} size={30} />
      </span>
      <div className="notif-empty-t">{title}</div>
      <p className="notif-empty-b">{body}</p>
    </div>
  );
}

/**
 * The one notifications sheet, opened by the header bell of every hub (home, services, postpartum) and the
 * profile screen, and the only home of health alerts (old `/alerts` links open it too). A filter switches between
 * everything and the unread only. Open warnings (urgent / follow-up) come first as cards with their own actions;
 * notifications and calm alerts (suggestion / info) share one list split into «تازه» and «قبلی‌تر», read rows
 * faded with a ✓✓ tick. «همه را خواندم» reads every notification and acknowledges the calm alerts — never a warning,
 * which needs its own «دیدم، ممنون».
 */
export function NotificationsSheet() {
  const t = useTranslations('notifications');
  const timeLabel = useTimeLabel(t);
  const [filter, setFilter] = useState<FeedFilter>('all');

  const notificationsQuery = useNotifications();
  const alertsQuery = useAlerts('open');
  const alerts = alertsQuery.data?.pages.flatMap((p) => p.items) ?? [];
  const warnings = alerts.filter(isWarning);
  const announcements = alerts.filter((a) => !isWarning(a));
  const markRead = useMarkNotificationRead();
  const markAllRead = useMarkAllNotificationsRead();
  const alertAction = useAlertAction();

  const feed = groupFeed(notificationsQuery.data?.items ?? [], announcements, filter);
  const shownWarnings = filter === 'unread' ? warnings.filter((w) => w.state === 'active') : warnings;
  const unreadWarnings = warnings.filter((w) => w.state === 'active').length;
  const unreadTotal = feed.unread + unreadWarnings;
  const busy = markRead.isPending || markAllRead.isPending || alertAction.isPending;

  const readRow = (row: FeedRow) => {
    if (busy) return;
    if (row.kind === 'notification') markRead.mutate(row.id);
    else alertAction.mutate({ id: Number(row.id), action: 'ack' });
  };

  const readAll = () => {
    if (busy) return;
    if ((notificationsQuery.data?.unreadCount ?? 0) > 0) markAllRead.mutate();
    for (const row of feed.fresh) if (row.kind === 'alert') alertAction.mutate({ id: Number(row.id), action: 'ack' });
  };

  if (notificationsQuery.isPending || alertsQuery.isPending) return null;

  const nothingAtAll = alerts.length === 0 && (notificationsQuery.data?.items.length ?? 0) === 0;
  const nothingShown = shownWarnings.length === 0 && feed.fresh.length === 0 && feed.earlier.length === 0;
  const row = (r: FeedRow) => (
    <FeedRowItem key={r.key} row={r} time={timeLabel(r.at)} onRead={() => readRow(r)} busy={busy} t={t} />
  );

  return (
    <section className="notif-section">
      {nothingAtAll ? null : (
        <div className="notif-toolbar">
          <SegmentedTabs<FeedFilter>
            label={t('filter.label')}
            value={filter}
            onChange={setFilter}
            tabs={[
              { value: 'all', label: t('filter.all') },
              { value: 'unread', label: unreadTotal > 0 ? t('filter.unreadCount', { count: unreadTotal }) : t('filter.unread') },
            ]}
            pilot={(value) => pilot(`notifications.filter:${value}`)}
          />
          {feed.unread > 0 ? (
            <div className="notif-actions">
              <span className="notif-summary">{t('summary', { count: unreadTotal })}</span>
              <button type="button" className="notif-markall" onClick={readAll} disabled={busy} {...pilot('notifications.mark-all')}>
                <Icon name="checkCheck" size={16} />
                {t('markAllRead')}
              </button>
            </div>
          ) : null}
        </div>
      )}

      {nothingAtAll ? (
        <EmptyState icon="bell" title={t('empty.title')} body={t('empty.body')} />
      ) : nothingShown ? (
        <EmptyState icon="checkCircle" title={t('caughtUp.title')} body={t('caughtUp.body')} />
      ) : null}

      {shownWarnings.length > 0 ? (
        <section className="notif-group" aria-label={t('sections.alerts')}>
          <h3 className="notif-group-t is-warning">
            <Icon name="warning" size={16} />
            {t('sections.alerts')}
          </h3>
          <AlertCards items={shownWarnings} history={false} />
        </section>
      ) : null}

      <FeedGroup title={t('groups.new')} rows={feed.fresh}>{row}</FeedGroup>
      <FeedGroup title={t('groups.earlier')} rows={feed.earlier}>{row}</FeedGroup>
      <LoadMoreAlerts state="open" />
      {filter === 'all' ? <AlertHistory /> : null}
    </section>
  );
}
