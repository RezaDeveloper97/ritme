'use client';

import Link from 'next/link';
import { useLocale, useTranslations } from 'next-intl';
import { useRouter } from 'next/navigation';

import { useLocalized } from '@/shared/i18n';
import { formatNumber, optionLabel, useListParams } from '@/shared/lib';
import {
  Badge,
  CrudRowActions,
  DataTable,
  Icon,
  Pagination,
  Panel,
  Select,
  useRowCommands,
  type Column,
} from '@/shared/ui';

import { articlesApi, type Article } from '../api/articles';
import { useArticleTargetLabel } from './target-labels';

/** /articles (Blade articles.index): title, phases, category, published state. */
export function ArticlesScreen() {
  const t = useTranslations('articles');
  const tc = useTranslations('crud');
  const locale = useLocale();
  const router = useRouter();
  const localize = useLocalized();
  const targetLabel = useArticleTargetLabel();
  const list = useListParams({ audience: 'all' });
  const audienceFilter = list.params.filters.audience;
  // `audience=all` (the default) is not an audience: the API lists every article for it.
  const query = articlesApi.useList(list.query);
  const phases = articlesApi.useOptions().data?.phases;
  const commands = useRowCommands({ toggle: articlesApi.useAction('toggle'), remove: articlesApi.useRemove() });

  const columns: Column<Article>[] = [
    { key: 'id', header: '#', cell: (a) => formatNumber(a.id, locale), className: 'cell-num w-14 text-muted' },
    { key: 'title', header: t('titleField'), cell: (a) => localize(a.title) || '—', className: 'cell-wrap font-semibold' },
    {
      key: 'audience',
      header: t('audience'),
      cell: (a) => <Badge tone={a.audience === 'companion' ? 'brand' : 'neutral'}>{targetLabel('audiences', a.audience)}</Badge>,
    },
    {
      key: 'phases',
      header: t('phases'),
      cell: (a) =>
        a.audience === 'companion' ? (
          a.companion_phases.length ? (
            <span className="flex flex-wrap gap-1">
              {a.companion_phases.map((p) => (
                <Badge key={p}>{targetLabel('partnerPhases', p)}</Badge>
              ))}
            </span>
          ) : (
            <span className="text-muted">{t('allPhases')}</span>
          )
        ) : a.cycle_phases.length ? (
          <span className="flex flex-wrap gap-1">
            {a.cycle_phases.map((p) => (
              <Badge key={p}>{optionLabel(phases, p)}</Badge>
            ))}
          </span>
        ) : (
          <span className="text-muted">{t('allPhases')}</span>
        ),
      className: 'cell-wrap',
    },
    { key: 'category', header: t('category'), cell: (a) => a.category || '—' },
    {
      key: 'status',
      header: tc('status'),
      cell: (a) => (a.is_published ? <Badge tone="green">{t('published')}</Badge> : <Badge tone="amber">{t('draft')}</Badge>),
    },
    { key: 'sort', header: tc('sortOrder'), cell: (a) => formatNumber(a.sort_order, locale), className: 'cell-num' },
    {
      key: 'actions',
      header: <span className="sr-only">{tc('actions')}</span>,
      cell: (a) => (
        <CrudRowActions
          id={a.id}
          editHref={`/articles/${a.id}`}
          commands={commands}
          active={a.is_published}
          activeLabels={[t('unpublish'), t('publish')]}
        />
      ),
      className: 'cell-actions',
    },
  ];

  return (
    <Panel
      title={t('title')}
      bodyClassName=""
      actions={
        <Link href="/articles/new" className="btn btn-primary btn-sm">
          <Icon name="plus" size={15} />
          {t('new')}
        </Link>
      }
    >
      <div className="filter-bar">
        <Select
          label={t('audience')}
          className="w-40"
          value={audienceFilter}
          onChange={(e) => list.setFilter('audience', e.target.value)}
          options={[
            { value: 'all', label: t('audienceAll') },
            { value: 'user', label: t('audiences.user') },
            { value: 'companion', label: t('audiences.companion') },
          ]}
        />
      </div>
      <DataTable
        columns={columns}
        items={query.data?.items}
        rowKey={(a) => a.id}
        loading={query.isPending}
        error={query.error}
        onRetry={() => query.refetch()}
        onRowClick={(a) => router.push(`/articles/${a.id}`)}
        emptyText={audienceFilter === 'all' ? t('empty') : t('emptyFiltered')}
        caption={t('title')}
      />
      <Pagination meta={query.data?.meta} onPage={list.setPage} />
    </Panel>
  );
}
