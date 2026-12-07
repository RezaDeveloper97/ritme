'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useEffect, useMemo, useState, type ReactNode } from 'react';

import { DEFAULT_RANGE, usePrefetchAnalysisSummary } from '@/entities/analysis';
import { readLifeModeHint } from '@/entities/user';

import { Link, useRouter, type Locale } from '@/shared/i18n';
import { calendarSystem, monthName, todayParts } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import { useMounted } from '@/shared/lib/use-mounted';
import { EmptyState, Icon, PrimaryButton, SegmentedTabs, Skeleton, SkeletonGroup, SkyLayer } from '@/shared/ui';
import { BottomNav, useNavMode } from '@/widgets/bottom-nav';
import { HeaderActions } from '@/widgets/notification-bell';

import { hubVariant, readsHubSummary } from '../model/hub';
import type { AnalysisTab } from '../model/tab';
import { AnalysisHub } from './AnalysisHub';
import '@/shared/ui/styles/an.css';
import './anh.css';

/** `/analysis/monthly/<ym>` for this month in the reader's calendar («گزارش مهر»). */
function useReportLink(): { href: string; month: string } {
  const loc = useLocale() as Locale;
  const { year, month } = todayParts(loc);
  const ym = `${year}-${String(month).padStart(2, '0')}`;
  return { href: `/analysis/monthly/${ym}?calendar=${calendarSystem(loc)}`, month: monthName(month, loc) };
}

/**
 * `/analysis` (B-N3-08): the «تحلیل» bottom-nav tab. One header for the whole page — the title, with the
 * monthly-report link beside it in the modes that have one — then two tabs: «نمای کلی» (the hub) and
 * «تاریخچه» (`historyPanel`, the cycle history from screens/cycle, composed in by the route; `/cycle`
 * redirects here). The header never changes with the tab, so switching doesn't move it. The life-stage
 * mode picks the hub — see {@link hubVariant}. `ttcHub` is the TTC hub
 * (screens/analysis-ttc, B-N3-11), composed in by the route so the two screen
 * slices never import each other. `pregnancyHub` is the pregnancy hub
 * (screens/analysis-pregnancy, B-N3-12), composed in the same way, and
 * `postpartumHub` the postpartum hub (screens/analysis-postpartum, B-N5-07).
 * `predictions` is the «پیش‌بینی‌ها» card (widgets/cycle-predictions), moved here from «امروز»;
 * the cycle hub shows it under its header (the TTC hub gets its own copy from the route).
 */
export function AnalysisPage({
  ttcHub,
  pregnancyHub,
  postpartumHub,
  historyPanel,
  predictions,
  initialTab = 'analysis',
}: {
  ttcHub?: ReactNode;
  pregnancyHub?: ReactNode;
  postpartumHub?: ReactNode;
  historyPanel?: ReactNode;
  predictions?: ReactNode;
  initialTab?: AnalysisTab;
} = {}) {
  const t = useTranslations('analysis.hub');
  const tTabs = useTranslations('analysis.tabs');
  const [tab, setTab] = useState<AnalysisTab>(historyPanel ? initialTab : 'analysis');
  // A link to this same route with another `?tab=` (the predictions card's cycle-length row)
  // re-renders with a new `initialTab` but keeps the state, so follow it.
  useEffect(() => {
    if (historyPanel) setTab(initialTab);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialTab]);
  const changeTab = (next: AnalysisTab) => {
    setTab(next);
    // Keep the URL shareable / back-safe without a server round-trip.
    const url = new URL(window.location.href);
    if (next === 'history') url.searchParams.set('tab', 'history');
    else url.searchParams.delete('tab');
    window.history.replaceState(window.history.state, '', url);
  };
  const router = useRouter();
  const mounted = useMounted();
  const { mode, pending } = useNavMode();
  const variant = hubVariant(mode);
  const report = useReportLink();
  // The monthly report is the cycle report: the modes with a hub of their own have none.
  // While the life-stage read is still out, start the hub's summary read beside it when this device last saw a
  // mode that lands on the hub — otherwise the two requests run one after the other (life-stage, then summary).
  const hint = useMemo(() => (mounted ? readLifeModeHint() : null), [mounted]);
  usePrefetchAnalysisSummary(DEFAULT_RANGE, pending && tab === 'analysis' && readsHubSummary(hint));
  const hasReport = mounted && !pending && mode !== 'ttc' && mode !== 'postpartum' && variant !== 'pregnancy';

  let content;
  if (tab === 'history' && historyPanel) {
    content = historyPanel;
  } else if (!mounted || pending) {
    content = (
      <SkeletonGroup label={t('loading')} className="an-skel">
        <Skeleton shape="block" className="an-skel-finding" />
        <Skeleton shape="card" />
      </SkeletonGroup>
    );
  } else if (mode === 'ttc' && ttcHub) {
    content = ttcHub;
  } else if (mode === 'postpartum' && postpartumHub) {
    content = postpartumHub;
  } else if (variant === 'pregnancy' && pregnancyHub) {
    content = pregnancyHub;
  } else if (variant === 'pregnancy') {
    // Fallback when the route composes no pregnancy hub.
    content = (
      <div className="an-hub">
        <EmptyState
          icon="heart"
          title={t('pregnancy.title')}
          body={t('pregnancy.body')}
          action={
            <PrimaryButton block={false} onClick={() => router.push('/pregnancy')}>
              {t('pregnancy.cta')}
            </PrimaryButton>
          }
        />
      </div>
    );
  } else {
    // The «پیش‌بینی‌ها» card only for the plain cycle hub (teen / menopause have no predictions card).
    content = <AnalysisHub variant={variant} predictions={mode === 'cycle' ? predictions : undefined} />;
  }

  return (
    <div className="view an-page">
      <SkyLayer />
      <div className="scroll an-scroll">
        <header className="anh-top">
          <h1 className="an-title">{t('title')}</h1>
          <div className="anh-actions">
            {hasReport ? (
              <Link href={report.href} className="an-report" {...pilot('analysis.report')}>
                <Icon name="note" size={15} strokeWidth={1.8} />
                {t('report', { month: report.month })}
              </Link>
            ) : null}
            <HeaderActions
              className="nb-hbtn is-soft"
              pilotBell={pilot('analysis.header:bell')}
              pilotTheme={pilot('analysis.header:theme')}
            />
          </div>
        </header>
        {historyPanel ? (
          <SegmentedTabs
            label={tTabs('label')}
            value={tab}
            tabs={[
              { value: 'analysis', label: tTabs('analysis') },
              { value: 'history', label: tTabs('history') },
            ]}
            onChange={changeTab}
            pilot={(v) => pilot(`analysis.tab:${v}`)}
            className="an-tabs"
          />
        ) : null}
        {content}
      </div>
      <BottomNav />
    </div>
  );
}
