'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useSearchParams } from 'next/navigation';
import { useEffect, useState } from 'react';

import { formatCredits, useAiCredits } from '@/entities/ai-credit';
import {
  membershipOf,
  PlusCrown,
  planFromParam,
  plansForChannel,
  storeAvailable,
  usePlusPlans,
  type PlusStatus,
} from '@/entities/plus';
import { usePlusFlowExit, useStartPlusTrial } from '@/features/purchase-plus';
import { track } from '@/shared/analytics';
import { useBillingChannel } from '@/shared/billing';
import { pilot } from '@/shared/pilot';
import { useRouter, type Locale } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import {
  EmptyState,
  HeaderButton,
  Icon,
  PrimaryButton,
  SecondaryButton,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
  StatusPill,
} from '@/shared/ui';
import '@/shared/ui/styles/plus.css';

import { PlanCards } from './PlanCards';
import { PlusBenefits, PlusFaq } from './PlusDetails';

/**
 * «ریتمی پلاس» plans + benefits (`/plus`, B-N2-07, `nbl_Prem_Paywall` + `nbl_Prem_Plans`): one page that opens on
 * the plan cards (from `GET /plus/plans`, preselected by `?plan=`), then what Plus adds (expandable rows), what stays
 * free and the FAQ, with «ادامه · <plan>» to checkout and the first-subscription trial line. `/plus/plans` redirects
 * here. `PlusPage` shows it to anyone without a running subscription — with a plain «اشتراک فعالی نداری» pill and
 * the extra credits kept from an earlier period, so nobody mistakes it for their own subscription page — and to a
 * member who asked to buy (`?plan=` / `?buy=1`, e.g. «خرید اشتراک» during the trial). `status` is undefined when
 * signed out.
 */
export function PaywallView({ status }: { status: PlusStatus | undefined }) {
  const t = useTranslations('plus');
  const tc = useTranslations('aiCredit');
  const router = useRouter();
  const loc = useLocale() as Locale;
  const params = useSearchParams();
  const query = usePlusPlans();
  const credits = useAiCredits();
  const trial = useStartPlusTrial(query.data);
  const exit = usePlusFlowExit({ close: '/profile', finish: '/home' });
  const { channel, ready } = useBillingChannel();
  const [chosen, setChosen] = useState<number | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    track({ name: 'plus_paywall_view', props: { surface: 'other' } });
  }, []);

  const isPlus = status?.isPlus ?? false;
  const none = !status || membershipOf(status).kind === 'none';
  const trialDays = query.data?.trialDays ?? 0;
  const canTrial = !isPlus && (status?.trialAvailable ?? false) && trialDays > 0;
  // Extra credits outlive a subscription (docs/ai-credits.md): say they are kept, not that they are usable.
  const keptCredits = none && credits.data ? credits.data.extra.remaining : 0;

  // Store builds sell only what the store has a SKU for (and only if the server has that store on).
  const unavailable = !!query.data && channel !== 'web' && !storeAvailable(query.data, channel);
  const plans = !query.data || unavailable ? [] : channel === 'web' ? query.data.plans : plansForChannel(query.data.plans, channel);
  const selected = plans.find((p) => p.id === chosen) ?? planFromParam(plans, params.get('plan'));

  const onTrial = () => {
    setNotice(null);
    trial.start({
      onSuccess: () => router.replace('/plus/success?trial=1'),
      onError: () => setNotice(t('paywall.trialFailed')),
    });
  };

  let planBody;
  if (query.isPending || !ready) {
    planBody = (
      <SkeletonGroup label={t('loading')} className="plus-plans" {...pilot('plus.plan', 'choice')}>
        <Skeleton shape="card" />
        <Skeleton shape="card" />
        <Skeleton shape="card" />
      </SkeletonGroup>
    );
  } else if (query.isError) {
    planBody = (
      <EmptyState
        icon="crown"
        title={t('error.title')}
        body={t('error.body')}
        action={
          <PrimaryButton icon="refresh" loading={query.isFetching} onClick={() => void query.refetch()}>
            {t('retry')}
          </PrimaryButton>
        }
      />
    );
  } else if (unavailable) {
    planBody = <EmptyState icon="crown" title={t('plans.storeUnavailableTitle')} body={t('plans.storeUnavailableBody')} />;
  } else if (!plans.length) {
    planBody = <EmptyState icon="crown" title={t('plans.empty')} />;
  } else {
    planBody = (
      <>
        <PlanCards plans={plans} value={selected?.id ?? null} onChange={setChosen} />
        <ul className="plus-perks">
          {canTrial && channel === 'web' ? <Perk text={t('plans.perks.trial', { days: formatNumber(trialDays, loc) })} /> : null}
          <Perk text={t('plans.perks.devices')} />
        </ul>
      </>
    );
  }

  return (
    <div className="view plus-page">
      <SkyLayer />
      <div className="scroll plus-scroll">
        <div className="plus-topbar">
          <HeaderButton label={t('close')} icon="x" onClick={exit.close} />
        </div>

        <div className="plus-hero is-compact">
          {none ? <StatusPill tone="neutral">{t('manage.noneTitle')}</StatusPill> : null}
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

        <section className="plus-section" aria-labelledby="plus-plans-title">
          <h2 id="plus-plans-title" className="plus-section-title">
            {t('plans.title')}
          </h2>
          <p className="plus-lead">{t('plans.lead')}</p>
          {planBody}
        </section>

        <PlusBenefits />

        <PlusFaq />
      </div>

      <div className="plus-footer">
        {selected ? (
          <PrimaryButton onClick={() => router.push(`/plus/checkout?plan=${selected.id}`)}>
            {t('plans.cta', { plan: selected.title })}
          </PrimaryButton>
        ) : null}
        {canTrial ? (
          <SecondaryButton variant="text" loading={trial.isPending} onClick={onTrial}>
            {t('paywall.trial', { days: formatNumber(trialDays, loc) })}
          </SecondaryButton>
        ) : null}
      </div>
    </div>
  );
}

function Perk({ text }: { text: string }) {
  return (
    <li className="plus-perk">
      <Icon name="check" size={16} strokeWidth={2.4} />
      <span>{text}</span>
    </li>
  );
}

