'use client';

import Link from 'next/link';
import { useLocale, useTranslations } from 'next-intl';

import { useLocalized } from '@/shared/i18n';
import { formatDateTime, formatNumber, useListParams } from '@/shared/lib';
import {
  Badge,
  DataTable,
  PageHeader,
  Pagination,
  Panel,
  Select,
  SearchInput,
  type Column,
} from '@/shared/ui';

import { bookingsApi, type AdminBooking } from '../api/telemed';
import { bookingTone, paymentTone, rialsToToman } from '../lib/format';

/**
 * /telemed/bookings — visits with their payment state (admin-api.md §19c). Ritme has no refunds and no cancellations
 * (user decision 2026-12-03): the refund queue tab and «mark refunded» were removed; old `refunded` / `refund_pending`
 * rows stay readable through the payment filter and badge.
 */
export function BookingsScreen() {
  const t = useTranslations('telemed.bookings');
  const locale = useLocale();
  const localize = useLocalized();
  const list = useListParams({ status: 'all', payment_status: 'all' });
  const status = list.params.filters.status ?? 'all';
  const payment = list.params.filters.payment_status ?? 'all';
  const query = bookingsApi.useList({
    page: list.query.page,
    per_page: list.query.per_page,
    ...(list.params.q ? { q: list.params.q } : {}),
    ...(status === 'all' ? {} : { status }),
    ...(payment === 'all' ? {} : { payment_status: payment }),
  });
  const n = (v: number) => formatNumber(v, locale);

  const columns: Column<AdminBooking>[] = [
    {
      key: 'ref',
      header: t('reference'),
      cell: (b) => (
        <span dir="ltr" className="font-mono text-xs">
          {b.reference}
        </span>
      ),
    },
    {
      key: 'doctor',
      header: t('doctor'),
      cell: (b) => (
        <Link href={`/telemed/doctors/${b.doctor.id}`} className="text-brand no-underline hover:underline" dir="auto">
          {localize(b.doctor.name) || `#${b.doctor.id}`}
        </Link>
      ),
    },
    {
      key: 'patient',
      header: t('patient'),
      cell: (b) => (
        <Link href={`/users/${b.user_id}`} className="text-brand no-underline hover:underline" dir="ltr">
          {b.user_mobile ?? `#${b.user_id}`}
        </Link>
      ),
    },
    { key: 'mode', header: t('modeHeader'), cell: (b) => t(`mode.${b.mode}` as 'mode.video') },
    { key: 'starts', header: t('startsAt'), cell: (b) => formatDateTime(b.starts_at, locale), className: 'cell-num whitespace-nowrap' },
    {
      key: 'status',
      header: t('status'),
      cell: (b) => <Badge tone={bookingTone(b.status)}>{t(`statusName.${b.status}` as 'statusName.held')}</Badge>,
    },
    {
      key: 'payment',
      header: t('payment'),
      cell: (b) => (
        <span className="flex flex-col items-start gap-1">
          <Badge tone={paymentTone(b.payment_status)}>{t(`paymentName.${b.payment_status}` as 'paymentName.paid')}</Badge>
          {b.refund_ref ? (
            <span dir="ltr" className="text-xs text-muted">
              {b.refund_ref}
            </span>
          ) : null}
        </span>
      ),
    },
    {
      key: 'total',
      header: t('total'),
      cell: (b) => `${n(rialsToToman(b.total_rials))} ${t('toman')}`,
      className: 'cell-num whitespace-nowrap',
    },
  ];

  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={t('title')} />
      <Panel bodyClassName="">
        <div className="filter-bar">
          <SearchInput value={list.params.q} onChange={list.setSearch} placeholder={t('searchPlaceholder')} />
          <Select
            aria-label={t('status')}
            value={status}
            onChange={(e) => list.setFilter('status', e.target.value)}
            options={[
              { value: 'all', label: t('allStatuses') },
              ...(query.data?.statuses ?? []).map((s) => ({ value: s, label: t(`statusName.${s}` as 'statusName.held') })),
            ]}
          />
          <Select
            aria-label={t('payment')}
            value={payment}
            onChange={(e) => list.setFilter('payment_status', e.target.value)}
            options={[
              { value: 'all', label: t('allPayments') },
              ...(query.data?.payment_statuses ?? []).map((s) => ({ value: s, label: t(`paymentName.${s}` as 'paymentName.paid') })),
            ]}
          />
        </div>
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
    </div>
  );
}
