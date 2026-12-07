'use client';

import { clsx } from 'clsx';
import { useTranslations } from 'next-intl';
import { useMemo, useState, type ReactNode } from 'react';

import { DEFAULT_RANGE, HUB_RANGES, useAnalysisSummary, type AnalysisSummary, type HubRangeKey } from '@/entities/analysis';
import { isRangeDenial, PlusRangePaywall, usePlusRangeLocked } from '@/entities/plus';
import { pilot } from '@/shared/pilot';
import { useMounted } from '@/shared/lib/use-mounted';
import { openSheet } from '@/shared/sheet';
import { plusDenialOf } from '@/shared/ui/plus-gate';
import {
  EmptyState,
  Icon,
  InfoNote,
  PrimaryButton,
  SecondaryButton,
  SegmentedTabs,
  Skeleton,
  SkeletonGroup,
} from '@/shared/ui';

import { asksForCycles, hasNoData, isNudge, shelveCards, visibleCards, type HubCard, type HubVariant } from '../model/hub';
import {
  CycleCard,
  LockedShelf,
  MoodPhaseCard,
  PendingShelf,
  RecentCyclesCard,
  SleepMoodCard,
  SymptomsCard,
  VitalsCard,
  WeightCard,
} from './HubCards';
import '@/shared/ui/styles/an.css';
import './anh.css';

function HubSkeleton({ label }: { label: string }) {
  return (
    <SkeletonGroup label={label} className="an-skel">
      <Skeleton shape="block" className="an-skel-finding" />
      <Skeleton shape="card" />
      <Skeleton shape="card" />
      <Skeleton shape="card" />
    </SkeletonGroup>
  );
}

function renderCard(card: HubCard, summary: AnalysisSummary, variant: HubVariant) {
  const s = summary.sections;
  switch (card) {
    case 'cycle':
      return <CycleCard key={card} section={s.cycle} />;
    case 'recentCycles':
      return <RecentCyclesCard key={card} section={s.recentCycles} hideFertility={variant !== 'cycle'} />;
    case 'symptoms':
      return <SymptomsCard key={card} section={s.symptoms} cycleNudge={asksForCycles(variant)} />;
    case 'moodByPhase':
      return <MoodPhaseCard key={card} section={s.moodByPhase} />;
    case 'sleepMood':
      return <SleepMoodCard key={card} section={s.sleepMood} />;
    case 'weight':
      return <WeightCard key={card} section={s.weight} />;
    case 'vitals':
      return <VitalsCard key={card} section={s.vitals} />;
    case 'labs':
      return null;
  }
}

/**
 * The analysis hub for cycle / teen / menopause, under the page's title and tabs: the forecast, then
 * «الگوها و روندها» — one row with the range, the top finding, the analyses that have a result as full cards
 * (each links to its detail screen, B-N3-09/10), and two short shelves for the rest: what more logging would
 * open, and what Plus would. No empty or paywall card ever takes a full card's room.
 */
export function AnalysisHub({ variant, predictions }: { variant: HubVariant; predictions?: ReactNode }) {
  const t = useTranslations('analysis.hub');
  const tCorr = useTranslations('analysis.correlations');
  const mounted = useMounted();
  const [range, setRange] = useState<HubRangeKey>(DEFAULT_RANGE);
  const rangeIsLocked = usePlusRangeLocked(range);
  const query = useAnalysisSummary(range, { enabled: !rangeIsLocked });
  const denial = plusDenialOf(query.error);
  const paywalled = rangeIsLocked || isRangeDenial(denial);
  const summary = query.data;

  const shelves = useMemo(
    () => (summary ? shelveCards(visibleCards(summary, variant), summary) : { ready: [], pending: [], locked: [] }),
    [summary, variant],
  );
  const noData = summary ? hasNoData(summary) : false;
  // The checklist replaces the top finding only when that finding is the nudge and there is a list to show.
  const checklist = summary ? isNudge(summary) && shelves.pending.length > 0 : false;
  const updating = query.isPlaceholderData && query.isFetching;
  const corrShown = shelves.ready.includes('moodByPhase') || shelves.ready.includes('sleepMood');

  let body;
  if (mounted && paywalled) {
    body = <PlusRangePaywall />;
  } else if (!mounted || (query.isPending && query.fetchStatus !== 'idle')) {
    body = <HubSkeleton label={t('loading')} />;
  } else if (query.isError || !summary) {
    body = (
      <EmptyState
        icon="warning"
        title={t('error.title')}
        body={t('error.body')}
        action={
          <SecondaryButton icon="refresh" onClick={() => void query.refetch()} loading={query.isFetching}>
            {t('error.retry')}
          </SecondaryButton>
        }
      />
    );
  } else {
    body = (
      <div className={clsx('an-content', updating && 'is-updating')} aria-busy={updating || undefined}>
        {checklist ? (
          // Nothing to report yet: what each analysis still needs, in its own unit, instead of one
          // «N more days» sentence that reads as «log every day for N days».
          <PendingShelf
            cards={shelves.pending}
            summary={summary}
            variant={variant}
            checklist
            onLog={noData ? () => openSheet('log') : undefined}
          />
        ) : (
          <section className="anh-insight" aria-labelledby="an-finding-title">
            <span className="anh-insight-badge" aria-hidden>
              <Icon name="sparkle" size={18} />
            </span>
            <div className="anh-insight-body">
              <h3 id="an-finding-title" className="anh-insight-over">
                {t('topFinding', { range: t(`ranges.${range}`) })}
              </h3>
              <p className="anh-insight-text">{summary.topFinding.text}</p>
            </div>
          </section>
        )}

        {noData && !checklist ? (
          <EmptyState
            icon="chart"
            title={t('empty.title')}
            body={t('empty.body')}
            action={
              <PrimaryButton icon="plus" block={false} onClick={() => openSheet('log')} {...pilot('analysis.log')}>
                {t('empty.cta')}
              </PrimaryButton>
            }
          />
        ) : (
          <>
            {shelves.ready.map((card) => renderCard(card, summary, variant))}
            {checklist ? null : <PendingShelf cards={shelves.pending} summary={summary} variant={variant} />}
          </>
        )}
        <LockedShelf cards={shelves.locked} />
        {corrShown ? <InfoNote>{tCorr('not_causal')}</InfoNote> : null}
      </div>
    );
  }

  return (
    <div className="an-hub">
      {predictions}
      <section className="anh-trends" aria-labelledby="an-trends-title">
        {/* Sticky: while the cards scroll by, the range they answer to stays in view. */}
        <div className="anh-bar">
          <h2 id="an-trends-title" className="an-section-title">
            {t('trends.title')}
          </h2>
          <SegmentedTabs
            label={t('rangeLabel')}
            value={range}
            tabs={HUB_RANGES.map((r) => ({ value: r, label: t(`ranges.${r}`) }))}
            onChange={setRange}
            pilot={(v) => pilot(`analysis.range:${v}`)}
            className="anh-range"
          />
        </div>
        {body}
      </section>
    </div>
  );
}
