'use client';

import Link from 'next/link';
import { useLocale, useTranslations } from 'next-intl';

import { useLocalized } from '@/shared/i18n';
import { excerpt, formatDateTime, formatNumber, useListParams } from '@/shared/lib';
import { Badge, DataTable, Icon, Pagination, Panel, type BadgeTone, type Column } from '@/shared/ui';

import { useBroadcasts, type Broadcast } from '../api/broadcasts';

const STATUS_TONE: Record<string, BadgeTone> = { queued: 'neutral', sending: 'amber', sent: 'green', failed: 'red' };
const STATUSES = ['queued', 'sending', 'sent', 'failed'] as const;
const AUDIENCE_KEYS = { all: 'audienceAll', segment: 'audienceSegment', mobiles: 'audienceMobiles' } as const;

/** /broadcasts — every notification an admin sent, newest first. */
export function BroadcastsScreen() {
  const t = useTranslations('broadcasts');
  const locale = useLocale();
  const localize = useLocalized();
  const list = useListParams();
  const query = useBroadcasts(list.query);

  const audienceLabel = (b: Broadcast) => {
    if (b.audience === 'segment') return t('toSegment', { name: b.segment?.name ?? '—' });
    if (b.audience === 'mobiles') return t('toMobiles', { count: b.requested ?? 0 });
    const key = AUDIENCE_KEYS[b.audience as keyof typeof AUDIENCE_KEYS];
    return key ? t(key) : b.audience;
  };
  const statusLabel = (status: string) =>
    (STATUSES as readonly string[]).includes(status) ? t(`status.${status as (typeof STATUSES)[number]}`) : status;

  const columns: Column<Broadcast>[] = [
    { key: 'id', header: '#', cell: (b) => formatNumber(b.id, locale), className: 'cell-num w-14 text-muted' },
    {
      key: 'title',
      header: t('titleField'),
      cell: (b) => (
        <div>
          <div>{excerpt(localize(b.title), 80) || '—'}</div>
          {localize(b.body) ? <div className="text-muted">{excerpt(localize(b.body), 120)}</div> : null}
        </div>
      ),
      className: 'cell-wrap',
    },
    { key: 'audience', header: t('audience'), cell: audienceLabel },
    { key: 'recipients', header: t('recipients'), cell: (b) => formatNumber(b.recipients, locale), className: 'cell-num' },
    {
      key: 'status',
      header: t('statusField'),
      cell: (b) => <Badge tone={STATUS_TONE[b.status] ?? 'neutral'}>{statusLabel(b.status)}</Badge>,
    },
    { key: 'by', header: t('sentBy'), cell: (b) => b.created_by?.name ?? '—' },
    { key: 'created', header: t('sentAt'), cell: (b) => formatDateTime(b.created_at, locale) || '—' },
  ];

  return (
    <Panel
      title={t('title')}
      bodyClassName=""
      actions={
        <Link href="/broadcasts/new" className="btn btn-primary btn-sm">
          <Icon name="plus" size={15} />
          {t('new')}
        </Link>
      }
    >
      <DataTable
        columns={columns}
        items={query.data?.items}
        rowKey={(b) => b.id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => query.refetch()}
        emptyText={t('empty')}
        caption={t('title')}
      />
      <Pagination meta={query.data?.meta} onPage={list.setPage} />
    </Panel>
  );
}
