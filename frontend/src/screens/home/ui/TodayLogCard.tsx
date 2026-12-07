'use client';

import { useLocale, useTranslations } from 'next-intl';

import { useMemo } from 'react';

import { useLogDay, useLogPreferences, useLogTaxonomy } from '@/entities/health-log';
import type { Locale } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { formatNumber, toApiDate, today } from '@/shared/lib/date';
import { useRouter } from '@/shared/i18n';
import { openSheet } from '@/shared/sheet';
import { IconCircle, type IconName, type Tone } from '@/shared/ui';
import { PlusBadge } from '@/shared/ui/plus-gate';

import { summarizeTodayLog } from '../model/today-log';
import '@/shared/ui/styles/ch.css';

interface Tile {
  key: 'period' | 'symptoms' | 'assistant';
  icon: IconName;
  tone: Tone;
  title: string;
  sub: string;
  /** Items logged; 0 = nothing yet, null = logged without a count. Only the accessible name reads it. */
  count: number | null;
  /** A Plus feature: the card carries the «پلاس» badge. */
  plus?: boolean;
}

/**
 * Today's log row (nbl_Cycle_Home), right under the ring: three cards — «ثبت پریود», «ثبت علائم», «دستیار سلامت» —
 * with the logging streak above them. No «ثبت امروز» heading (user request, 2026-12-04).
 * «ثبت پریود» opens the period date editor in place via `onEditPeriod` (the same editor as the ring's edit button —
 * the user stays on Today); «ثبت علائم» (+) opens the whole log sheet (`?sheet=log`, B-N3-03) at its top — the way
 * into that sheet since the nav FAB (+) was removed — and its summary lists logged symptoms and moods;
 * «دستیار سلامت» (Plus badge) opens the assistant hub /assistant — it replaced «ثبت همراه» (user request, 2026-12-07).
 * The hub itself is behind the AI gate; this card only navigates. Each card is one target.
 */
export function TodayLogCard({ streakDays, onEditPeriod }: { streakDays: number | null; onEditPeriod: () => void }) {
  const t = useTranslations('home.nb.log');
  const tSheet = useTranslations('logSheet');
  const tPlus = useTranslations('plus.gate');
  const loc = useLocale() as Locale;
  const router = useRouter();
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

  const logged = [...summary.symptoms, ...summary.moods];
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
      sub: logged.length ? list(logged) : t('empty'),
      count: logged.length,
    },
    {
      key: 'assistant',
      icon: 'sparkle',
      tone: 'data',
      title: t('assistant'),
      sub: t('assistantHint'),
      count: null,
      plus: true,
    },
  ];

  // Centred card (user request, 2026-11-22): the 3D icon on top, then title and summary — no corner badge.
  const body = (tile: Tile) => (
    <>
      {tile.plus ? <PlusBadge label={tPlus('label')} className="ch-log-plus" /> : null}
      <IconCircle icon={tile.icon} tone={tile.tone} size="lg" outlined className="ch-log-icon" />
      <span className="ch-log-title">{tile.title}</span>
      <span className="ch-log-sub">{tile.sub}</span>
    </>
  );

  // «ثبت پریود» / «ثبت علائم» already say what they do; the assistant card adds its sub line and «پلاس».
  const label = (tile: Tile) =>
    [tile.title, tile.count !== 0 ? tile.sub : null, tile.plus ? tPlus('label') : null].filter(Boolean).join(' · ');

  const open = (key: Tile['key']) => {
    if (key === 'period') onEditPeriod();
    else if (key === 'symptoms') openSheet('log'); // the whole log sheet, top of it — no section anchor
    else router.push('/assistant');
  };

  return (
    <section className="ch-log" aria-label={t('title')} aria-busy={isPending || undefined}>
      {/* No visible heading (user request, 2026-12-04); the streak line stays: days in a row with a log. */}
      {streakDays != null && streakDays > 1 && (
        <div className="ch-card-head">
          <span className="ch-streak">{t('streak', { n: formatNumber(streakDays, loc) })}</span>
        </div>
      )}
      <div className="ch-log-grid">
        {tiles.map((tile) => (
            <button
              key={tile.key}
              type="button"
              onClick={() => open(tile.key)}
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
