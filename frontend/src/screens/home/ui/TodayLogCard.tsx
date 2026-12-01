'use client';

import { useLocale, useTranslations } from 'next-intl';

import { useMemo } from 'react';

import { useLogDay, useLogPreferences, useLogTaxonomy } from '@/entities/health-log';
import type { Locale } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { formatNumber, toApiDate, today } from '@/shared/lib/date';
import { openSheet } from '@/shared/sheet';
import { IconCircle, type IconName, type Tone } from '@/shared/ui';

import { summarizeTodayLog } from '../model/today-log';
import '@/shared/ui/styles/ch.css';

interface Tile {
  key: 'period' | 'symptoms' | 'mood';
  icon: IconName;
  tone: Tone;
  title: string;
  sub: string;
  /** Items logged; 0 = nothing yet, null = logged without a count. Only the accessible name reads it. */
  count: number | null;
}

/**
 * «ثبت امروز» (nbl_Cycle_Home): three cards — «ثبت پریود», «علائم», «حال و روحیه» — with the logging
 * streak (user request, 2026-11-22). «ثبت پریود» opens the period date editor in place via `onEditPeriod`
 * (the same editor as the ring's edit button — the user stays on Today);
 * «علائم» (+) opens the whole log sheet (`?sheet=log`, B-N3-03) at its top, no section anchor — it is the way
 * into that sheet since the nav FAB (+) was removed; «حال و روحیه» opens it on the mood section. Each card is one target.
 */
export function TodayLogCard({ streakDays, onEditPeriod }: { streakDays: number | null; onEditPeriod: () => void }) {
  const t = useTranslations('home.nb.log');
  const tSheet = useTranslations('logSheet');
  const loc = useLocale() as Locale;
  const { data: day, isPending } = useLogDay(toApiDate(today()));
  const taxonomy = useLogTaxonomy();
  const prefs = useLogPreferences();
  const unknown = tSheet('unknownValue');
  const summary = useMemo(() => {
    const extraLabels: Record<string, string> = {};
    for (const item of prefs.data?.customItems ?? []) extraLabels[item.code] = item.label;
    return summarizeTodayLog(day?.categories, taxonomy.data?.categories ?? [], { extraLabels, unknown });
  }, [day, taxonomy.data, prefs.data, unknown]);

  // Every logged item; the sub line clamps when it runs out of room.
  const list = (items: string[]) => items.join(' · ');

  const tiles: Tile[] = [
    {
      key: 'period',
      icon: 'drop',
      tone: 'period',
      title: t('period'),
      sub: summary.bleeding ?? t('periodHint'),
      count: summary.bleeding === null ? 0 : null,
    },
    {
      key: 'symptoms',
      icon: 'plus',
      tone: 'brand',
      title: t('symptoms'),
      sub: summary.symptoms.length ? list(summary.symptoms) : t('empty'),
      count: summary.symptoms.length,
    },
    {
      key: 'mood',
      icon: 'smile',
      tone: 'data',
      title: t('mood'),
      sub: summary.moods.length ? list(summary.moods) : t('empty'),
      count: summary.moods.length,
    },
  ];

  // Centred card (user request, 2026-11-22): the 3D icon on top, then title and summary — no corner badge.
  const body = (tile: Tile) => (
    <>
      <IconCircle icon={tile.icon} tone={tile.tone} size="lg" outlined className="ch-log-icon" />
      <span className="ch-log-title">{tile.title}</span>
      <span className="ch-log-sub">{tile.sub}</span>
    </>
  );

  // «ثبت پریود» already says what it does; the empty sections read «ثبت علائم» / «ثبت حال و روحیه».
  const label = (tile: Tile) =>
    tile.count !== 0 ? `${tile.title} · ${tile.sub}` : tile.key === 'period' ? tile.title : t('add', { name: tile.title });

  return (
    <section className="ch-log" aria-busy={isPending || undefined}>
      <div className="ch-card-head">
        <h2 className="ch-card-title">{t('title')}</h2>
        {streakDays != null && streakDays > 1 && (
          <span className="ch-streak">{t('streak', { n: formatNumber(streakDays, loc) })}</span>
        )}
      </div>
      <div className="ch-log-grid">
        {tiles.map((tile) => (
            <button
              key={tile.key}
              type="button"
              onClick={() =>
                tile.key === 'period'
                  ? onEditPeriod()
                  : tile.key === 'symptoms'
                    ? openSheet('log') // the whole «ثبت امروز» sheet, top of it — no section anchor
                    : openSheet('log', `${toApiDate(today())}:${tile.key}`)
              }
              className="nb-card ch-log-tile"
              {...pilot(`home.log-card:${tile.key}`)}
              aria-label={label(tile)}
            >
              {body(tile)}
            </button>
        ))}
      </div>
    </section>
  );
}
