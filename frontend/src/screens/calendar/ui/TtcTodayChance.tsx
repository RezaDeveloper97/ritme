'use client';

import { useLocale, useTranslations } from 'next-intl';

import { useAppModules } from '@/entities/app-module';
import { useCycleToday } from '@/entities/cycle';
import { useLifeStage, useUserProfile } from '@/entities/user';
import type { Locale } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { usePredictionSlots } from '@/widgets/cycle-predictions';
import { FertilityChanceCard, FertilityTiles } from '@/widgets/fertility-tiles';

import './ttc.css';

/**
 * «شانس بارداری امروز» and its three quick tiles (LH · دمای پایه · رابطه), under the calendar of the TTC
 * «باروری» tab (user request, 2026-12-04 — they used to sit on the Today home). Always about today, whatever
 * day is selected in the grid. Only for a user trying to conceive with the TTC module on and fertility not
 * suppressed (the same gate the home used); nothing otherwise.
 */
export function TtcTodayChance() {
  const tf = useTranslations('fertility');
  const th = useTranslations('home');
  const loc = useLocale() as Locale;
  const modules = useAppModules();
  const lifeMode = useLifeStage().data?.mode ?? null;
  const profileQuery = useUserProfile();
  const todayQuery = useCycleToday();
  const { limits, fmt, windowSlot, ovulationDate, nextPeriodDate } = usePredictionSlots();

  const ttc =
    modules.ttc &&
    (lifeMode === null || lifeMode === 'ttc' || lifeMode === 'cycle') &&
    profileQuery.data?.health?.pregnancyIntention === 'trying' &&
    !limits.hideFertility;
  if (!ttc) return null;

  const view = todayQuery.data?.cycleView ?? null;
  const loading = todayQuery.isPending;
  const level = view?.fertilityLevel ?? null;
  const levelLabel = level && level !== 'unknown' ? tf(`chance.levels.${level}`) : tf('chance.levels.unknown');
  const daysToOvulation = view?.daysToOvulation ?? null;
  // In the window the line names the days left to ovulation, never a fixed «۲ روز» that fits one day only.
  const description =
    view?.mainPhase === 'fertile' && daysToOvulation != null && daysToOvulation >= 0
      ? tf('home.chanceCard.inWindow', { days: daysToOvulation, n: formatNumber(daysToOvulation, loc) })
      : view?.dailyCard?.subtitle || th('nextPeriod.phaseDesc');

  return (
    <div className="sec-tight cal-ttc">
      <FertilityChanceCard
        title={tf('home.chanceCard.title')}
        level={loading ? null : level}
        levelLabel={loading ? '—' : levelLabel}
        description={loading ? '' : description}
        windowStart={windowSlot ? fmt(windowSlot.start) : null}
        ovulation={ovulationDate}
        nextPeriod={nextPeriodDate}
        loading={loading}
      />
      <FertilityTiles />
    </div>
  );
}
