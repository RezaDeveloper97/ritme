'use client';

import clsx from 'clsx';
import { useFormatter, useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { useCycleToday } from '@/entities/cycle';
import { PeriodDateEditor } from '@/features/log-period';
import { Link, useDirection, type Locale } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { formatDayMonth, fromApiDate, shiftMonth, toParts, today } from '@/shared/lib/date';
import { useMounted } from '@/shared/lib/use-mounted';
import {
  Card,
  EmptyState,
  Icon,
  InfoNote,
  PrimaryButton,
  SecondaryButton,
  Skeleton,
  SkeletonGroup,
  StatusPill,
} from '@/shared/ui';

import { useCycleHistory } from '../api/queries';
import { barGeometry, barScale, rangeBand, rangeSide } from '../model/bars';
import { flagHintKind } from '../model/flag-hint';
import type { CycleHistory, CycleHistoryRow } from '../model/schema';
import './cyh.css';

/**
 * «تاریخچه» — the cycle history tab of `/analysis` (B-N1-08; the route composes it in, `/cycle` redirects there).
 * One summary card (the regularity verdict over the three medians), then the cycles themselves: every bar on one
 * day scale with the user's usual range drawn as a band behind them, so a short or long cycle is seen at once.
 * Every number comes from `GET /cycle/history`; nothing is estimated here (§11: descriptive, never diagnostic).
 */
export function CycleHistoryPanel() {
  const t = useTranslations('cycle');
  const mounted = useMounted();
  const query = useCycleHistory();
  const [editorOpen, setEditorOpen] = useState(false);
  const loc = useLocale() as Locale;

  // «Add previous cycles» opens on last month: the user is adding the past.
  const now = toParts(today(), loc);
  const lastMonth = shiftMonth(now.year, now.month, -1);

  const data = query.data;
  const hint = flagHintKind(useCycleToday().data?.cycleView?.clinicalFlags);
  const loading = !mounted || query.isLoading;

  return (
    <div className="cyh-panel">
      {loading ? (
        <HistorySkeleton label={t('loading')} />
      ) : query.isError || !data ? (
        <Card className="cyh-error" role="alert">
          <p className="cyh-error-t">{t('history.error')}</p>
          <SecondaryButton block={false} onClick={() => query.refetch()}>
            {t('retry')}
          </SecondaryButton>
        </Card>
      ) : data.cycles.length === 0 ? (
        <EmptyState
          icon="drop"
          title={t('history.empty.title')}
          body={t('history.empty.body')}
          action={
            <PrimaryButton icon="plus" onClick={() => setEditorOpen(true)} {...pilot('cycle.add-previous')}>
              {t('history.addPrevious')}
            </PrimaryButton>
          }
        />
      ) : (
        <>
          <Summary data={data} />
          <CycleList data={data} onAdd={() => setEditorOpen(true)} />
          <SymptomsLink />
          {hint ? (
            <InfoNote>
              <strong>{t('flagHint.title')}</strong> {t(`flagHint.${hint}`)}
            </InfoNote>
          ) : null}
        </>
      )}

      <PeriodDateEditor open={editorOpen} onClose={() => setEditorOpen(false)} initialView={lastMonth} intent="edit" />
    </div>
  );
}

/** The verdict («چرخه‌هایت منظم‌اند») over the three numbers it is drawn from. */
function Summary({ data }: { data: CycleHistory }) {
  const t = useTranslations('cycle');
  const format = useFormatter();
  const num = (v: number | null) => (v === null ? '—' : format.number(v));
  const settled = data.regularity !== 'not_enough_data';
  const tone = data.regularity === 'regular' ? 'is-data' : data.regularity === 'irregular' ? 'is-warm' : 'is-quiet';

  return (
    <Card as="section" padding="none" className="cyh-sum" aria-labelledby="cyh-sum-title">
      <div className="cyh-verdict">
        <span className={clsx('cyh-verdict-i', tone)} aria-hidden>
          <Icon name={data.regularity === 'regular' ? 'check' : 'info'} size={20} strokeWidth={2.2} />
        </span>
        <div className="cyh-verdict-b">
          <h2 id="cyh-sum-title" className="cyh-verdict-t">
            {t(`history.verdict.${data.regularity}`)}
          </h2>
          <p className="cyh-verdict-s">
            {data.range && settled
              ? t('history.verdict.range', {
                  inRange: data.inRange,
                  total: data.total,
                  min: data.range.min,
                  max: data.range.max,
                })
              : t('history.verdict.notEnough')}
          </p>
        </div>
      </div>
      <dl className="cyh-stats">
        <Stat label={t('history.stats.cycle')} value={num(data.medianCycle)} unit={t('history.stats.median')} tone="brand" />
        <Stat label={t('history.stats.period')} value={num(data.medianPeriod)} unit={t('history.stats.days')} tone="period" />
        <Stat
          label={t('history.stats.spread')}
          value={data.spread === null ? '—' : t('history.stats.spreadValue', { n: data.spread })}
          unit={t('history.stats.days')}
          tone="data"
        />
      </dl>
    </Card>
  );
}

function Stat({ label, value, unit, tone }: { label: string; value: string; unit: string; tone: 'brand' | 'period' | 'data' }) {
  return (
    <div className="cyh-stat">
      <dt className="cyh-stat-l">{label}</dt>
      <dd className="cyh-stat-d">
        <b className={clsx('cyh-stat-v', `is-${tone}`)}>{value}</b>
        <span className="cyh-stat-u">{unit}</span>
      </dd>
    </div>
  );
}

/** «چرخه‌ها»: the add button in the heading, the legend above the bars it explains, one row per cycle. */
function CycleList({ data, onAdd }: { data: CycleHistory; onAdd: () => void }) {
  const t = useTranslations('cycle');
  const scale = barScale(data.cycles, data.predicted);
  const band = data.range ? rangeBand(data.range, scale) : null;

  return (
    <section className="cyh-cycles" aria-labelledby="cyh-list-title">
      <header className="cyh-sect">
        <div className="cyh-sect-b">
          <h2 id="cyh-list-title" className="cyh-sect-t">
            {t('history.listTitle')}
          </h2>
          <p className="cyh-sect-s">{t('history.subtitle', { n: data.basedOn })}</p>
        </div>
        <button type="button" className="cyh-add" onClick={onAdd} {...pilot('cycle.add-previous')}>
          <Icon name="plus" size={16} strokeWidth={2.4} />
          {t('history.addPrevious')}
        </button>
      </header>

      <Card padding="none" className="cyh-list">
        <ul className="cyh-legend" aria-hidden>
          <li>
            <span className="cyh-key is-period" />
            {t('history.legend.period')}
          </li>
          <li>
            <span className="cyh-key is-cycle" />
            {t('history.legend.cycle')}
          </li>
          {data.range ? (
            <li>
              <span className="cyh-key is-band" />
              {t('history.legend.band', { min: data.range.min, max: data.range.max })}
            </li>
          ) : null}
        </ul>
        <ul className="cyh-rows" aria-label={t('history.listLabel')}>
          {data.cycles.map((row) => (
            <CycleRow key={row.start} row={row} scale={scale} band={band} range={data.range} predicted={data.predicted} />
          ))}
        </ul>
      </Card>
    </section>
  );
}

function CycleRow({
  row,
  scale,
  band,
  range,
  predicted,
}: {
  row: CycleHistoryRow;
  scale: number;
  band: { start: number; size: number } | null;
  range: CycleHistory['range'];
  predicted: number;
}) {
  const t = useTranslations('cycle');
  const format = useFormatter();
  const loc = useLocale() as Locale;
  const start = formatDayMonth(fromApiDate(row.start), loc);
  const geo = barGeometry(row, scale);
  // The current cycle also shows how far the prediction reaches, as the faint track tail.
  const predictedPct = row.isCurrent ? Math.min(100, (predicted / scale) * 100) : 0;
  const side = row.inRange === false ? rangeSide(row.length, range) : null;

  const dates = row.isCurrent
    ? t('history.toToday', { from: start })
    : t('history.range', { from: start, to: formatDayMonth(fromApiDate(row.end ?? row.start), loc) });
  const period = row.periodOngoing ? t('history.periodOngoing') : t('history.periodDays', { n: row.periodDays });

  return (
    <li className={clsx('cyh-row', row.isCurrent && 'is-current')}>
      <div className="cyh-row-head">
        <p className="cyh-row-t">
          {dates}
          {row.isCurrent ? <StatusPill tone="brand">{t('history.current')}</StatusPill> : null}
        </p>
        <p className="cyh-row-n">
          {row.isCurrent ? (
            t.rich('history.currentDay', { n: row.length, b: (chunks) => <b className="cyh-row-num">{chunks}</b> })
          ) : (
            <>
              <b className="cyh-row-num">{format.number(row.length)}</b>
              <span className="cyh-row-u">{t('history.days')}</span>
            </>
          )}
        </p>
      </div>
      <div
        className={clsx('cyh-bar', row.isCurrent && 'is-current')}
        role="img"
        aria-label={`${t('history.barLabel', { length: row.length, period: row.periodDays })}${side ? ` — ${t(`history.side.${side}`)}` : ''}`}
      >
        {row.isCurrent ? <span className="cyh-bar-pred" style={{ inlineSize: `${predictedPct}%` }} /> : null}
        <span className="cyh-bar-cycle" style={{ inlineSize: `${geo.cycle}%` }} />
        <span className="cyh-bar-period" style={{ inlineSize: `${geo.period}%` }} />
        {band ? <span className="cyh-bar-band" style={{ insetInlineStart: `${band.start}%`, inlineSize: `${band.size}%` }} /> : null}
      </div>
      <div className="cyh-row-foot">
        <span className="cyh-row-s">
          {row.isCurrent ? `${period} · ${t('history.predicted', { n: predicted })}` : period}
        </span>
        {side ? <StatusPill tone="warm">{t(`history.side.${side}`)}</StatusPill> : null}
      </div>
    </li>
  );
}

/** The way from the cycles to what repeats inside them. */
function SymptomsLink() {
  const t = useTranslations('cycle');
  const rtl = useDirection() === 'rtl';
  return (
    <Link href="/cycle/symptoms" className="cyh-link" {...pilot('cycle.symptoms')}>
      <span className="cyh-link-i" aria-hidden>
        <Icon name="symptom" size={18} strokeWidth={2} />
      </span>
      <span className="cyh-link-b">
        <b className="cyh-link-t">{t('history.symptomPattern')}</b>
        <span className="cyh-link-s">{t('history.symptomPatternSub')}</span>
      </span>
      <Icon name={rtl ? 'chevronLeft' : 'chevronRight'} size={18} className="cyh-link-go" />
    </Link>
  );
}

function HistorySkeleton({ label }: { label: string }) {
  return (
    <SkeletonGroup label={label} className="cyh-skel">
      <Skeleton shape="block" className="cyh-skel-sum" />
      <Skeleton shape="block" className="cyh-skel-list" />
    </SkeletonGroup>
  );
}
