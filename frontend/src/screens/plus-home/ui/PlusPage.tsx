'use client';

import { useTranslations } from 'next-intl';
import { useSearchParams } from 'next/navigation';
import { useEffect } from 'react';

import { membershipOf, usePlusStatus } from '@/entities/plus';
import { useRouter } from '@/shared/i18n';
import { useMounted } from '@/shared/lib/use-mounted';
import { EmptyState, PrimaryButton, ScreenHeader, Skeleton, SkeletonGroup, SkyLayer } from '@/shared/ui';
import { useNavMode } from '@/widgets/bottom-nav';

import { MemberView } from './MemberView';
import { PaywallView } from './PaywallView';
import '@/shared/ui/styles/plus.css';

/**
 * `/plus` — one page for Plus and «اعتبار هوشمند» (user request 2026-12-07). A running subscription or trial sees
 * its membership (days left, credits left, usage, subscription actions); anyone else sees only the plans and
 * benefits, so a free user is never shown a credits page that looks like hers. A member who asked to buy
 * (`?plan=<id>` from checkout's «تغییر», `?buy=1` from «خرید اشتراک» during the trial) gets the plans too.
 * Teen mode never sees an upsell (QUESTIONS #70) and is sent back to «من».
 */
export function PlusPage() {
  const t = useTranslations('plus');
  const router = useRouter();
  const mounted = useMounted();
  const navMode = useNavMode().mode;
  const status = usePlusStatus();
  const params = useSearchParams();
  const wantsPlans = params.has('plan') || params.has('buy');

  useEffect(() => {
    if (navMode === 'teen') router.replace('/profile');
  }, [navMode, router]);

  if (navMode === 'teen') return <div className="view plus-page" />;

  // The status query waits for the stored token, so the server and the first client pass both draw the skeleton.
  if (!mounted || status.isLoading) {
    return (
      <div className="view plus-page">
        <SkyLayer />
        <div className="scroll plus-scroll">
          <SkeletonGroup label={t('loading')} className="plus-manage plus-loading">
            <Skeleton shape="card" />
            <Skeleton shape="card" />
            <Skeleton shape="card" />
          </SkeletonGroup>
        </div>
      </div>
    );
  }

  // Unknown is not «no subscription»: a member must not be told she has none because one read failed.
  if (status.isError && !status.data) {
    return (
      <div className="view plus-page">
        <SkyLayer />
        <div className="scroll plus-scroll">
          <ScreenHeader title={t('paywall.title')} onBack={() => router.back('/profile')} backLabel={t('back')} />
          <EmptyState
            icon="crown"
            title={t('error.title')}
            body={t('error.body')}
            action={
              <PrimaryButton icon="refresh" loading={status.isFetching} onClick={() => void status.refetch()}>
                {t('retry')}
              </PrimaryButton>
            }
          />
        </div>
      </div>
    );
  }

  if (status.data && membershipOf(status.data).kind !== 'none' && !wantsPlans) return <MemberView status={status.data} />;
  // Signed out (no status query), no running period, or a member choosing a plan.
  return <PaywallView status={status.data} />;
}
