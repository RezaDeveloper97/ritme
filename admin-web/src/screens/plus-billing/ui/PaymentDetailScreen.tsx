'use client';

import { useLocale, useTranslations } from 'next-intl';

import { useLocalized } from '@/shared/i18n';
import { formatDate, formatDateTime, formatNumber } from '@/shared/lib';
import { LoadGate, PageHeader, Panel } from '@/shared/ui';

import { paymentsApi, type Payment } from '../api/billing';
import { purchaseLabel } from '../lib/purchase';
import { StatusBadge, Toman, UserCell } from './parts';

/** /plus/payments/:id — invoice, receipt (no card data), periods bought, admin actions (B-N2-09). Ritme has no refunds
 * (2026-12-03): no refund action here; old `refunded` rows and refund ledger lines still render. */
export function PaymentDetailScreen({ id }: { id: number }) {
  const t = useTranslations('plus.payments');
  const detail = paymentsApi.useDetail(id);
  return (
    <LoadGate queries={[detail]} header={<PageHeader title={t('detailTitle')} backHref="/plus/payments" backLabel={t('backToList')} />}>
      {() => (detail.data ? <PaymentDetail payment={detail.data.payment} /> : null)}
    </LoadGate>
  );
}

function PaymentDetail({ payment }: { payment: Payment }) {
  const t = useTranslations('plus.payments');
  const tp = useTranslations('plus');
  const locale = useLocale();
  const localize = useLocalized();
  const pct = formatNumber(payment.vat_rate_bps / 100, locale);

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title={<span dir="ltr">{payment.reference}</span>}
        backHref="/plus/payments"
        backLabel={t('backToList')}
        meta={
          <>
            <StatusBadge status={payment.status} />
            <span>{formatDateTime(payment.created_at, locale)}</span>
          </>
        }
      />

      <Panel title={t('amounts')} bodyClassName="">
        <dl className="facts">
          <div>
            <dt>{t('subtotal')}</dt>
            <dd>
              <Toman rials={payment.subtotal_rials} />
            </dd>
          </div>
          <div>
            <dt>{t('discount')}</dt>
            <dd className="flex flex-col items-start">
              <Toman rials={payment.discount_rials} />
              {payment.discount_code ? (
                <span dir="ltr" className="text-xs text-muted">
                  {payment.discount_code}
                </span>
              ) : null}
            </dd>
          </div>
          <div>
            <dt>{t('vatLine', { rate: pct })}</dt>
            <dd>
              <Toman rials={payment.vat_rials} />
            </dd>
          </div>
          <div>
            <dt>{t('total')}</dt>
            <dd>
              <Toman rials={payment.total_rials} />
            </dd>
          </div>
        </dl>
      </Panel>

      <Panel title={t('details')} bodyClassName="">
        <dl className="facts">
          <div>
            <dt>{t('payer')}</dt>
            <dd>
              <UserCell user={payment.user} />
            </dd>
          </div>
          <div>
            <dt>{t('plan')}</dt>
            <dd>
              {purchaseLabel(payment, localize, (title, count) => t('packCredits', { title, count })) ??
                tp('plans.months', { count: payment.duration_months })}
            </dd>
          </div>
          <div>
            <dt>{t('gateway')}</dt>
            <dd dir="ltr" className="rtl:text-end">
              {payment.gateway ?? t('noGateway')}
            </dd>
          </div>
          <div>
            <dt>{t('bankRef')}</dt>
            <dd dir="ltr" className="break-all rtl:text-end">
              {payment.receipt?.ref_id ?? '—'}
            </dd>
          </div>
          <div>
            <dt>{t('paidAt')}</dt>
            <dd>{formatDateTime(payment.paid_at, locale) || '—'}</dd>
          </div>
        </dl>
      </Panel>

      <Panel title={t('periods')}>
        {payment.subscriptions.length ? (
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {payment.subscriptions.map((s) => (
              <li key={s.id} className="flex flex-wrap items-center gap-2 text-sm">
                <StatusBadge status={s.status} />
                <span className="tabular-nums text-ink-3">
                  {formatDate(s.starts_at, locale)} — {formatDate(s.ends_at, locale)}
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="m-0 text-ink-3">{t('noPeriods')}</p>
        )}
      </Panel>

      <Panel title={t('history')}>
        {payment.actions.length ? (
          <ul className="m-0 flex list-none flex-col gap-3 p-0">
            {payment.actions.map((a) => (
              <li key={a.id} className="flex flex-col gap-0.5 text-sm">
                <span className="font-semibold">
                  {tp.has(`actions.${a.action}` as 'actions.invoice.refund') ? tp(`actions.${a.action}` as 'actions.invoice.refund') : a.action}
                  {a.amount_rials ? <> · <Toman rials={a.amount_rials} /></> : null}
                </span>
                <span className="text-xs text-muted">
                  {[a.admin.name, formatDateTime(a.created_at, locale), a.gateway_ref].filter(Boolean).join(' · ')}
                </span>
                {a.note ? <span className="text-ink-3" dir="auto">{a.note}</span> : null}
              </li>
            ))}
          </ul>
        ) : (
          <p className="m-0 text-ink-3">{t('noHistory')}</p>
        )}
      </Panel>

    </div>
  );
}
