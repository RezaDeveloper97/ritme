'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { formatCredits, useAiCredits } from '@/entities/ai-credit';
import { PlusCrown, usePlusPlans, type PlusStatus } from '@/entities/plus';
import { usePlusFlowExit, useRestorePlus, useStartPlusTrial } from '@/features/purchase-plus';
import { pilot } from '@/shared/pilot';
import { useRouter, type Locale } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { HeaderButton, Icon, PrimaryButton, SecondaryButton, SkyLayer, StatusPill } from '@/shared/ui';
import '@/shared/ui/styles/plus.css';

type FeatureKey = 'analysis' | 'prediction' | 'credits' | 'pdf' | 'sms' | 'tracking' | 'todo';

/** Free vs Plus rows of `nbl_Prem_Paywall` (marketing copy; prices come from the API). */
const FEATURES: readonly { key: FeatureKey; free: boolean }[] = [
  { key: 'analysis', free: false },
  { key: 'prediction', free: false },
  { key: 'credits', free: false },
  { key: 'pdf', free: false },
  { key: 'sms', free: false },
  { key: 'tracking', free: true },
  { key: 'todo', free: true },
];

/**
 * `/plus` without a running subscription or trial — the «ریتمی پلاس» paywall (B-N2-07, `nbl_Prem_Paywall` /
 * `nbd_Prem_Paywall`): close + «بازیابی خرید», a plain «اشتراک فعالی نداری» pill over the crown hero (so nobody
 * mistakes it for their own subscription page), extra credits kept from an earlier period, the free-vs-plus
 * table and the «انتخاب اشتراک» CTA with the first-subscription trial line. `status` is undefined when it could
 * not be read; the paywall is still the safe page to show. Teen mode never gets here (`PlusPage`).
 */
export function PaywallView({ status }: { status: PlusStatus | undefined }) {
  const t = useTranslations('plus');
  const tc = useTranslations('aiCredit');
  const router = useRouter();
  const loc = useLocale() as Locale;
  const plans = usePlusPlans();
  const credits = useAiCredits();
  const restore = useRestorePlus();
  const trial = useStartPlusTrial(plans.data);
  const exit = usePlusFlowExit({ close: '/profile', finish: '/home' });
  const [notice, setNotice] = useState<string | null>(null);

  const trialDays = plans.data?.trialDays ?? 0;
  const canTrial = (status?.trialAvailable ?? false) && trialDays > 0;
  // Extra credits outlive a subscription (docs/ai-credits.md): say they are kept, not that they are usable.
  const keptCredits = credits.data && credits.data.extra.remaining > 0 ? credits.data.extra.remaining : 0;

  const onRestore = () => {
    setNotice(null);
    restore.mutate(undefined, {
      // A restored subscription updates the status query, and `PlusPage` swaps to the member view by itself.
      onSuccess: (r) => setNotice(r.restored > 0 ? t('paywall.restored') : t('paywall.nothingToRestore')),
      onError: () => setNotice(t('paywall.restoreFailed')),
    });
  };

  const onTrial = () => {
    setNotice(null);
    trial.start({
      onSuccess: () => router.replace('/plus/success?trial=1'),
      onError: () => setNotice(t('paywall.trialFailed')),
    });
  };

  return (
    <div className="view plus-page">
      <SkyLayer />
      <div className="scroll plus-scroll">
        <div className="plus-topbar">
          <HeaderButton label={t('close')} icon="x" onClick={exit.close} />
          <button type="button" className="plus-link" onClick={onRestore} disabled={restore.isPending} aria-busy={restore.isPending || undefined}>
            {t('paywall.restore')}
          </button>
        </div>

        <div className="plus-hero">
          <StatusPill tone="neutral">{t('manage.noneTitle')}</StatusPill>
          <PlusCrown />
          <h1 className="plus-display">{t('paywall.title')}</h1>
          <p className="plus-lead">{t('paywall.lead')}</p>
          {keptCredits > 0 ? (
            <p className="plus-ref">{tc('card.locked', { count: formatCredits(keptCredits, loc) })}</p>
          ) : null}
        </div>

        {notice ? (
          <p className="plus-notice" role="status">
            {notice}
          </p>
        ) : null}

        <table className="nb-card plus-compare" aria-label={t('paywall.tableLabel')}>
          <thead>
            <tr>
              <th scope="col" className="plus-compare-feature">
                <span className="sr-only">{t('paywall.feature')}</span>
              </th>
              <th scope="col">{t('paywall.free')}</th>
              <th scope="col" className="is-plus">
                {t('paywall.plus')}
              </th>
            </tr>
          </thead>
          <tbody>
            {FEATURES.map((f) => (
              <tr key={f.key}>
                <th scope="row" className="plus-compare-feature">
                  {t(`paywall.features.${f.key}`)}
                </th>
                <td>
                  <Mark on={f.free} label={f.free ? t('paywall.included') : t('paywall.excluded')} />
                </td>
                <td className="is-plus">
                  <Mark on label={t('paywall.included')} plus />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {plans.data && plans.data.plans.some((p) => p.aiCredits > 0) ? (
          <ul className="nb-card plus-credit-list" aria-label={t('paywall.creditsLabel')}>
            {plans.data.plans
              .filter((p) => p.aiCredits > 0)
              .map((p) => (
                <li key={p.id} className="plus-credit-item">
                  <span>{p.title}</span>
                  <b>{t('plans.credits', { count: formatNumber(p.aiCredits, loc) })}</b>
                </li>
              ))}
          </ul>
        ) : null}
      </div>

      <div className="plus-footer">
        <PrimaryButton onClick={() => router.push('/plus/plans')} {...pilot('plus.open:plus-plans')}>
          {t('paywall.cta')}
        </PrimaryButton>
        {canTrial ? (
          <SecondaryButton variant="text" loading={trial.isPending} onClick={onTrial}>
            {t('paywall.trial', { days: formatNumber(trialDays, loc) })}
          </SecondaryButton>
        ) : null}
      </div>
    </div>
  );
}

function Mark({ on, label, plus }: { on: boolean; label: string; plus?: boolean }) {
  return (
    <span className={plus ? 'plus-mark is-plus' : 'plus-mark'} role="img" aria-label={label}>
      <Icon name={on ? 'check' : 'x'} size={on ? 17 : 16} strokeWidth={on ? 2.6 : 2.2} />
    </span>
  );
}
