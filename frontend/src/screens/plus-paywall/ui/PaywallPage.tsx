'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useSearchParams } from 'next/navigation';
import { useEffect, useState } from 'react';

import { PlusCrown, planFromParam, plansForChannel, storeAvailable, usePlusPlans, usePlusStatus } from '@/entities/plus';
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
} from '@/shared/ui';
import { useNavMode } from '@/widgets/bottom-nav';
import '@/shared/ui/styles/plus.css';

import { PlanCards } from './PlanCards';
import { PlusBenefits, PlusFaq } from './PlusDetails';

/**
 * «ریتمی پلاس» (`/plus`, B-N2-07, `nbl_Prem_Paywall` + `nbl_Prem_Plans`): one page that opens on the plan
 * cards (from `GET /plus/plans`, preselected by `?plan=`), then what Plus adds (expandable rows), what stays free
 * and the FAQ, with
 * «ادامه · <plan>» to checkout and the first-subscription trial line. `/plus/plans` redirects here. Teen mode
 * never sees an upsell (QUESTIONS #70) — it is sent back to «من».
 */
export function PaywallPage() {
  const t = useTranslations('plus');
  const router = useRouter();
  const loc = useLocale() as Locale;
  const params = useSearchParams();
  const navMode = useNavMode().mode;
  const status = usePlusStatus();
  const query = usePlusPlans();
  const trial = useStartPlusTrial(query.data);
  const exit = usePlusFlowExit({ close: '/profile', finish: '/home' });
  const { channel, ready } = useBillingChannel();
  const [chosen, setChosen] = useState<number | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    track({ name: 'plus_paywall_view', props: { surface: 'other' } });
  }, []);

  useEffect(() => {
    if (navMode === 'teen') router.replace('/profile');
  }, [navMode, router]);

  const isPlus = status.data?.isPlus ?? false;
  const trialDays = query.data?.trialDays ?? 0;
  const canTrial = !isPlus && (status.data?.trialAvailable ?? false) && trialDays > 0;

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

  if (navMode === 'teen') return <div className="view plus-page" />;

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
          <PlusCrown />
          <h1 className="plus-display">{t('paywall.title')}</h1>
          <p className="plus-lead">{isPlus ? t('paywall.active') : t('paywall.lead')}</p>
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
        {isPlus ? (
          <SecondaryButton variant="text" onClick={() => router.push('/plus/manage')} {...pilot('plus.open:plus-manage')}>
            {t('paywall.manage')}
          </SecondaryButton>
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

