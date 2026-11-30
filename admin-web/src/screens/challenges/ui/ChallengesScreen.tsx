'use client';

import Link from 'next/link';
import { useLocale, useTranslations } from 'next-intl';
import { useRouter } from 'next/navigation';

import { useLocalized } from '@/shared/i18n';
import { formatNumber, useListParams } from '@/shared/lib';
import {
  Badge,
  CrudRowActions,
  DataTable,
  Icon,
  Pagination,
  Panel,
  SearchInput,
  Select,
  useRowCommands,
  type Column,
} from '@/shared/ui';

import { challengesApi, type Challenge } from '../api/challenges';
import { CONDITION_GROUPS, specificity } from '../lib/conditions';
import { useConditionLabel } from './condition-labels';

const TONE = { modes: 'brand', phases: 'data', symptoms: 'neutral' } as const;

/** /challenges — «پیشنهادهای امروز»: search and status filters, conditions as chips. */
export function ChallengesScreen() {
  const t = useTranslations('challenges');
  const tc = useTranslations('crud');
  const locale = useLocale();
  const router = useRouter();
  const localize = useLocalized();
  const label = useConditionLabel();
  const list = useListParams({ status: 'all' });
  const query = challengesApi.useList(list.query);
  const commands = useRowCommands({ toggle: challengesApi.useAction('toggle'), remove: challengesApi.useRemove() });
  const filtered = Boolean(list.params.q || list.params.filters.status !== 'all');

  const columns: Column<Challenge>[] = [
    { key: 'id', header: '#', cell: (c) => formatNumber(c.id, locale), className: 'cell-num w-14 text-muted' },
    { key: 'title', header: t('titleField'), cell: (c) => localize(c.title) || '—', className: 'cell-wrap font-semibold' },
    {
      key: 'conditions',
      header: t('conditions.title'),
      cell: (c) =>
        c.conditions && specificity(c.conditions) > 0 ? (
          <span className="flex flex-wrap gap-1">
            {CONDITION_GROUPS.flatMap((g) =>
              (c.conditions?.[g] ?? []).map((code) => (
                <Badge key={`${g}:${code}`} tone={TONE[g]}>
                  {label(g, code)}
                </Badge>
              )),
            )}
          </span>
        ) : (
          <span className="text-muted">{t('conditions.everyone')}</span>
        ),
      className: 'cell-wrap',
    },
    { key: 'category', header: tc('category'), cell: (c) => c.category || '—' },
    { key: 'sort', header: tc('sortOrder'), cell: (c) => formatNumber(c.sort_order, locale), className: 'cell-num' },
    {
      key: 'status',
      header: tc('status'),
      cell: (c) => (c.is_active ? <Badge tone="green">{tc('active')}</Badge> : <Badge>{tc('inactive')}</Badge>),
    },
    {
      key: 'actions',
      header: <span className="sr-only">{tc('actions')}</span>,
      cell: (c) => <CrudRowActions id={c.id} editHref={`/challenges/${c.id}`} commands={commands} active={c.is_active} />,
      className: 'cell-actions',
    },
  ];

  return (
    <Panel
      title={t('title')}
      bodyClassName=""
      actions={
        <Link href="/challenges/new" className="btn btn-primary btn-sm">
          <Icon name="plus" size={15} />
          {t('new')}
        </Link>
      }
    >
      <div className="filter-bar">
        <SearchInput value={list.params.q} onChange={list.setSearch} placeholder={t('searchPlaceholder')} />
        <Select
          label={tc('status')}
          className="w-36"
          value={list.params.filters.status}
          onChange={(e) => list.setFilter('status', e.target.value)}
          options={[
            { value: 'all', label: t('statusAll') },
            { value: 'active', label: tc('active') },
            { value: 'inactive', label: tc('inactive') },
          ]}
        />
      </div>
      <p className="panel-note">{t('intro')}</p>
      <DataTable
        columns={columns}
        items={query.data?.items}
        rowKey={(c) => c.id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => query.refetch()}
        onRowClick={(c) => router.push(`/challenges/${c.id}`)}
        emptyText={filtered ? t('emptyFiltered') : t('empty')}
        caption={t('title')}
      />
      <Pagination meta={query.data?.meta} onPage={list.setPage} />
    </Panel>
  );
}
