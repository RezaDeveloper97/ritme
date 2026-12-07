'use client';

import { clsx } from 'clsx';
import { useLocale, useTranslations } from 'next-intl';

import {
  barShares,
  lowestIndex,
  shareOfMax,
  stripCells,
  type AnalysisSection,
  type AnalysisSummary,
  type Correlation,
  type HubCycle,
  type HubRecentCycle,
  type HubSymptoms,
  type HubVitals,
  type HubWeight,
  type MoodByPhase,
} from '@/entities/analysis';
import { Link, useRouter, type Locale } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { formatDecimal, formatNumber, fromApiDate, monthName, toParts } from '@/shared/lib/date';
import { BarChart, Icon, LineChart, PrimaryButton, StatusPill, type IconName, type Tone } from '@/shared/ui';
import { PlusBadge } from '@/shared/ui/plus-gate';

import { asksForCycles, cyclesMissing, signedDecimal, type HubCard as HubCardKey, type HubVariant } from '../model/hub';
import { HubCard, NotReady, ShelfRow, type HubTone } from './HubCard';
import '@/shared/ui/styles/an.css';
import './anh.css';

type T = ReturnType<typeof useTranslations<'analysis.hub'>>;

function useHub(): { t: T; loc: Locale; num: (n: number) => string; dec: (n: number) => string } {
  const t = useTranslations('analysis.hub');
  const loc = useLocale() as Locale;
  return {
    t,
    loc,
    num: (n: number) => formatNumber(n, loc),
    dec: (n: number) => formatDecimal(String(Math.round(n * 10) / 10), loc),
  };
}

const startMonth = (iso: string, loc: Locale): string => monthName(toParts(fromApiDate(iso), loc).month, loc);

/** Title key, icon, accent and detail screen of every card — shared by the full cards and the shelf rows. */
const CARD_META: Record<HubCardKey, { ns: 'cycle' | 'period' | 'symptoms' | 'mood' | 'sleep' | 'weight' | 'vitals' | 'labs'; icon: IconName; tone: HubTone; href: string; pilotKey?: string }> = {
  cycle: { ns: 'cycle', icon: 'chart', tone: 'brand', href: '/analysis/cycle' },
  recentCycles: { ns: 'period', icon: 'drop', tone: 'period', href: '/analysis/period' },
  symptoms: { ns: 'symptoms', icon: 'symptom', tone: 'bloom', href: '/analysis/symptoms' },
  moodByPhase: { ns: 'mood', icon: 'smile', tone: 'data', href: '/analysis/correlations', pilotKey: 'mood' },
  sleepMood: { ns: 'sleep', icon: 'sleep', tone: 'brand', href: '/analysis/correlations', pilotKey: 'sleep' },
  weight: { ns: 'weight', icon: 'scale', tone: 'data', href: '/analysis/body' },
  vitals: { ns: 'vitals', icon: 'heartLine', tone: 'warm', href: '/vitals' },
  labs: { ns: 'labs', icon: 'flask', tone: 'warm', href: '/analysis/labs' },
};

/** Head props of a full card. */
function head(card: HubCardKey, t: T) {
  const m = CARD_META[card];
  return { title: t(`${m.ns}.title`), icon: m.icon, tone: m.tone, href: m.href, pilotKey: m.pilotKey };
}

/**
 * «طول چرخه و پریود»: the two medians side by side (Lalezar), the regularity verdict beside the title and one
 * bar per recent cycle with its length on top.
 */
export function CycleCard({ section }: { section: AnalysisSection<HubCycle> }) {
  const { t, loc, num } = useHub();
  const c = section.data;
  const bars = c?.bars ?? [];
  const shares = barShares(bars.map((b) => b.length));
  const pill =
    c?.regularity === 'regular'
      ? { tone: 'data' as Tone, icon: 'check' as const, label: t('cycle.regular') }
      : c?.regularity === 'irregular'
        ? { tone: 'warm' as Tone, icon: undefined, label: t('cycle.irregular') }
        : null;
  const ready = section.ready && c?.medianCycle != null;
  return (
    <HubCard
      {...head('cycle', t)}
      badge={
        ready && pill ? (
          <StatusPill tone={pill.tone} icon={pill.icon}>
            {pill.label}
          </StatusPill>
        ) : null
      }
    >
      {ready && c ? (
        <span className="anh-stats">
          <span className="anh-stat">
            <span className="anh-stat-value">
              <span className="an-num">{num(c.medianCycle ?? 0)}</span>
              <span className="an-stat-unit">{t('cycle.unit')}</span>
            </span>
            <span className="anh-stat-label">{t('cycle.statCycle')}</span>
          </span>
          {c.medianPeriod != null ? (
            <span className="anh-stat">
              <span className="anh-stat-value">
                <span className="an-num is-period">{num(c.medianPeriod)}</span>
                <span className="an-stat-unit">{t('cycle.unit')}</span>
              </span>
              <span className="anh-stat-label">{t('cycle.statPeriod')}</span>
            </span>
          ) : null}
        </span>
      ) : (
        <NotReady>{t('cycle.notReady')}</NotReady>
      )}
      {bars.length ? (
        <span
          className="an-bars"
          role="img"
          aria-label={t('cycle.chart', { count: num(bars.length), list: bars.map((b) => num(b.length)).join('، ') })}
        >
          <span className="an-bars-row" aria-hidden>
            {bars.map((b, i) => (
              <span key={b.start} className={clsx('an-bar-col', i === bars.length - 1 && 'is-last', !b.inFigoRange && 'is-out')}>
                <span className="an-bar-value">{num(b.length)}</span>
                <span className="an-bar" style={{ blockSize: `${Math.round(shares[i] * 100)}%` }} />
              </span>
            ))}
          </span>
          <span className="an-bars-labels" aria-hidden>
            {bars.map((b) => (
              <span key={b.start}>{startMonth(b.start, loc)}</span>
            ))}
          </span>
        </span>
      ) : null}
    </HubCard>
  );
}

/** «پریود و تاریخچه سیکل‌ها»: the last 3 cycles as day dots (period / fertile / ovulation). */
export function RecentCyclesCard({
  section,
  hideFertility,
}: {
  section: AnalysisSection<HubRecentCycle[]>;
  /** Teen and menopause: period days only (no fertility content, B-N2-03). */
  hideFertility: boolean;
}) {
  const { t, loc, num } = useHub();
  const cycles = section.data ?? [];
  return (
    <HubCard {...head('recentCycles', t)}>
      <ul className="an-strips">
        {cycles.map((c) => {
          const month = startMonth(c.start, loc);
          const text = c.isCurrent
            ? t('period.rowCurrent', {
                month,
                day: num(c.daysSoFar ?? 1),
                length: num(c.length),
                period: num(c.periodDays),
              })
            : t('period.row', { month, length: num(c.length), period: num(c.periodDays) });
          return (
            <li key={c.start} className="an-strip">
              <span className="an-strip-month" aria-hidden>
                {month}
              </span>
              <span className="an-strip-dots" aria-hidden style={{ ['--an-days' as string]: c.length }}>
                {stripCells(c).map((cell) => {
                  const kind = hideFertility && cell.kind !== 'period' ? 'other' : cell.kind;
                  return <span key={cell.day} className={clsx('an-dot', `is-${kind}`, cell.future && 'is-future')} />;
                })}
              </span>
              <span className="an-strip-len" aria-hidden>
                {t('period.days', { n: num(c.length) })}
              </span>
              <span className="sr-only">{text}</span>
            </li>
          );
        })}
      </ul>
      <span className="an-legend" aria-hidden>
        {(hideFertility ? (['period'] as const) : (['period', 'fertile', 'ovulation'] as const)).map((k) => (
          <span key={k} className="an-legend-item">
            <span className={clsx('an-dot', `is-${k}`)} />
            {t(`period.legend.${k}`)}
          </span>
        ))}
      </span>
    </HubCard>
  );
}

/** «الگوی علائم»: the strongest pattern sentence + the top 3 symptoms as bars. */
export function SymptomsCard({ section, cycleNudge = true }: { section: AnalysisSection<HubSymptoms>; cycleNudge?: boolean }) {
  const { t, num } = useHub();
  const s = section.data;
  const top = s?.top ?? [];
  const shares = shareOfMax(top.map((x) => x.days));
  const h = s?.highlight ?? null;
  const missing = s ? Math.max(0, s.cyclesNeeded - s.cyclesCounted) : 0;
  const highlightKey = h
    ? h.relation === 'before_period' || h.relation === 'early'
      ? h.relation
      : h.startDay === h.endDay
        ? 'mid_day'
        : 'mid'
    : null;
  return (
    <HubCard {...head('symptoms', t)} sub={s && s.cyclesCounted > 0 ? t('symptoms.sub', { n: num(s.cyclesCounted) }) : undefined}>
      {h && highlightKey ? (
        <p className="an-highlight">
          {t.rich(`symptoms.highlight.${highlightKey}`, {
            symptom: h.label,
            days: num(h.days ?? 0),
            start: num(h.startDay),
            end: num(h.endDay),
            b: (chunks) => <b>{chunks}</b>,
          })}
        </p>
      ) : missing > 0 ? (
        <NotReady>{cycleNudge ? t('symptoms.notReady', { n: num(missing) }) : t('symptoms.notReadyNoCycle')}</NotReady>
      ) : null}
      {top.length ? (
        <ul className="an-hbars">
          {top.map((x, i) => (
            <li key={x.key} className="an-hbar nb-tone-bloom">
              <span className="an-hbar-label">{x.label}</span>
              <span className="an-hbar-track" aria-hidden>
                <span className="an-hbar-fill" style={{ inlineSize: `${shares[i]}%` }} />
              </span>
              <span className="an-hbar-value">{t('symptoms.count', { n: num(x.days) })}</span>
            </li>
          ))}
        </ul>
      ) : !h && missing === 0 ? (
        <NotReady>{t('symptoms.none')}</NotReady>
      ) : null}
    </HubCard>
  );
}

/**
 * «حال در فازهای سیکل» (Plus, §4.1): share of good-mood days per phase — only
 * phases with 10 mood-logged days carry a value (the rest read «—»); the
 * lowest phase is marked and the most frequent mood of each is listed.
 */
export function MoodPhaseCard({ section }: { section: AnalysisSection<MoodByPhase> }) {
  const { t, num } = useHub();
  const m = section.data;
  const phases = m?.phases ?? [];
  const tops = phases.filter((p) => p.ready && p.moods.length > 0);
  const low = lowestIndex(phases.map((p) => p.goodPct));
  const label = (p: (typeof phases)[number]) => t(`mood.phases.${p.phase}`);
  return (
    <HubCard {...head('moodByPhase', t)} plus>
      {section.ready && phases.length ? (
        <>
          <BarChart
            label={t('mood.chart', {
              list: phases.map((p) => `${label(p)} ${p.goodPct == null ? '—' : t('mood.pct', { n: num(p.goodPct) })}`).join('، '),
            })}
            height={130}
            max={100}
            bars={phases.map((p, i) => ({
              label: label(p),
              value: p.goodPct ?? 0,
              tone: i === low ? 'bloom' : 'data',
              highlight: true,
              valueLabel: p.goodPct == null ? undefined : t('mood.pct', { n: num(p.goodPct) }),
            }))}
          />
          <span className="an-caption">{t('mood.caption')}</span>
          {tops.length ? (
            tops.map((p) => (
              <p key={p.phase} className="an-card-note">
                {t('mood.topMood', { phase: label(p), mood: p.moods[0].label, pct: num(p.moods[0].pct) })}
              </p>
            ))
          ) : null}
          {m?.finding ? <p className="an-finding">{m.finding.text}</p> : null}
        </>
      ) : null}
    </HubCard>
  );
}

/** «خواب و حال» (Plus): irritable-mood share after short vs normal nights. */
export function SleepMoodCard({ section }: { section: AnalysisSection<Correlation> }) {
  const { t, num } = useHub();
  const c = section.data;
  return (
    <HubCard {...head('sleepMood', t)} plus>
      {section.ready && c ? (
        <>
          <ul className="an-hbars">
            {c.groups.map((g) => (
              <li key={g.key} className={clsx('an-hbar is-wide', g.key === 'sleep_under_6' ? 'nb-tone-brand' : 'nb-tone-data')}>
                <span className="an-hbar-label">{t(`sleep.groups.${g.key === 'sleep_under_6' ? 'sleep_under_6' : 'sleep_6_plus'}`)}</span>
                <span className="an-hbar-track" aria-hidden>
                  <span className="an-hbar-fill" style={{ inlineSize: `${Math.min(100, Math.max(0, g.pct))}%` }} />
                </span>
                <span className="an-hbar-value is-wide">{t('sleep.pct', { n: num(g.pct) })}</span>
              </li>
            ))}
          </ul>
          {c.finding ? <p className="an-finding">{c.finding.text}</p> : null}
        </>
      ) : null}
    </HubCard>
  );
}

/**
 * «وزن»: current weight (Lalezar), 30-day change and the 7-day moving average
 * line — from 3 weigh-ins in the last 14 days (§4.1); below that the card
 * says how many more.
 */
export function WeightCard({ section }: { section: AnalysisSection<HubWeight> }) {
  const { t, loc, dec } = useHub();
  const w = section.data;
  const points = w?.points ?? [];
  const delta = w?.delta30d != null ? signedDecimal(w.delta30d) : null;
  return (
    <HubCard {...head('weight', t)}>
      {section.ready && w?.current != null ? (
        <>
          <span className="an-stat">
            <span className="an-num">{dec(w.current)}</span>
            {delta ? (
              <span className="an-delta">
                {t.rich('weight.delta', {
                  delta: `${delta.sign}${formatDecimal(delta.abs, loc)}`,
                  n: (chunks) => <bdi dir="ltr">{chunks}</bdi>,
                })}
              </span>
            ) : null}
          </span>
          {points.length > 1 ? (
            <LineChart
              label={t('weight.chart')}
              height={80}
              series={[{ values: points.map((p) => p.avg7 ?? p.value), tone: 'data' }]}
              highlightIndex={points.length - 1}
            />
          ) : null}
        </>
      ) : null}
    </HubCard>
  );
}

/**
 * «علائم حیاتی» (§4.1): BP, fasting sugar and heart rate — mean and min–max per type once it has 2 readings on
 * 2 different days; a type below that reads «—». Opens the vitals hub (B-N6-02).
 */
export function VitalsCard({ section }: { section: AnalysisSection<HubVitals> }) {
  const { t, num } = useHub();
  const v = section.data;
  const bp = v?.bloodPressure?.ready ? v.bloodPressure : null;
  const sugar = v?.bloodSugar?.ready ? v.bloodSugar : null;
  const hr = v?.heartRate?.ready ? v.heartRate : null;
  // LTR-isolated «۱۲۰/۸۰» inside the RTL sentence (U+2066 … U+2069).
  const pair = (p: { systolic: number; diastolic: number }) => `\u2066${num(p.systolic)}/${num(p.diastolic)}\u2069`;
  return (
    <HubCard {...head('vitals', t)}>
      {section.ready && v ? (
        <dl className="an-vitals">
          <div>
            <dt>{t('vitals.bp')}</dt>
            <dd className="an-num is-md">
              {bp && bp.systolic != null && bp.diastolic != null ? (
                <bdi dir="ltr">{`${num(bp.systolic)}/${num(bp.diastolic)}`}</bdi>
              ) : (
                t('vitals.none')
              )}
            </dd>
            {bp?.min && bp.max ? (
              <dd className="an-caption">{t('vitals.range', { min: pair(bp.min), max: pair(bp.max) })}</dd>
            ) : null}
          </div>
          <div>
            <dt>{t('vitals.sugar')}</dt>
            <dd className="an-num is-md">{sugar?.avg != null ? num(sugar.avg) : t('vitals.none')}</dd>
            {sugar?.min != null && sugar.max != null ? (
              <dd className="an-caption">{t('vitals.range', { min: num(sugar.min), max: num(sugar.max) })}</dd>
            ) : null}
          </div>
          <div>
            <dt>{t('vitals.hr')}</dt>
            <dd className="an-num is-md">{hr?.avg != null ? num(hr.avg) : t('vitals.none')}</dd>
            {hr?.min != null && hr.max != null ? (
              <dd className="an-caption">{t('vitals.range', { min: num(hr.min), max: num(hr.max) })}</dd>
            ) : null}
          </div>
        </dl>
      ) : null}
    </HubCard>
  );
}

/** What a card still needs before it has a result («۳ بار دیگر وزنت را ثبت کن»). */
function pendingText(card: HubCardKey, summary: AnalysisSummary, variant: HubVariant, t: T, num: (n: number) => string): string {
  const s = summary.sections;
  switch (card) {
    case 'cycle':
    case 'recentCycles': {
      // In periods, not days: the minimum is two complete cycles, i.e. the next period starts, not daily logs.
      const missing = cyclesMissing(summary);
      if (missing === 0) return t('cycle.notReady');
      const next = s.cycle.data?.nextPeriodIn;
      if (missing === 1) return next != null ? t('cycle.pendingOneNext', { next: num(next) }) : t('cycle.pendingOne');
      return next != null ? t('cycle.pendingNext', { n: num(missing), next: num(next) }) : t('cycle.pending', { n: num(missing) });
    }
    case 'symptoms': {
      const d = s.symptoms.data;
      const missing = d ? Math.max(0, d.cyclesNeeded - d.cyclesCounted) : 0;
      if (missing === 0) return t('symptoms.none');
      return asksForCycles(variant) ? t('symptoms.notReady', { n: num(missing) }) : t('symptoms.notReadyNoCycle');
    }
    case 'moodByPhase': {
      const d = s.moodByPhase.data;
      return d && d.daysNeeded > 0 ? t('mood.notReadyDays', { n: num(d.daysNeeded) }) : t('mood.notReady');
    }
    case 'sleepMood': {
      const d = s.sleepMood.data;
      return d ? t('sleep.pending', { have: num(d.n), n: num(d.minDays) }) : t('sleep.notReady', { n: num(20) });
    }
    case 'weight': {
      const d = s.weight.data;
      return d && d.daysNeeded > 0 ? t('weight.notReadyLogs', { n: num(d.daysNeeded) }) : t('weight.notReady');
    }
    case 'vitals': {
      const d = s.vitals.data;
      return d ? t('vitals.notReadyMin', { readings: num(d.minReadings), days: num(d.minDays) }) : t('vitals.notReady');
    }
    case 'labs':
      return t('labs.empty');
  }
}

/** What Plus would show for a locked card. */
function lockedText(card: HubCardKey, t: T): string {
  if (card === 'moodByPhase') return t('mood.locked');
  if (card === 'sleepMood') return t('sleep.locked');
  return t('labs.locked');
}

/**
 * «با ثبت بیشتر باز می‌شود»: every analysis without a result yet, one row each, saying what is still missing.
 * Each row opens its detail screen, like the full card would.
 */
export function PendingShelf({
  cards,
  summary,
  variant,
  checklist = false,
  onLog,
}: {
  cards: readonly HubCardKey[];
  summary: AnalysisSummary;
  variant: HubVariant;
  /** Nothing has a result yet: the shelf heads the hub as «when will my analyses be ready». */
  checklist?: boolean;
  /** A brand-new user: the shelf carries the «log today» button the empty state used to. */
  onLog?: () => void;
}) {
  const { t, num } = useHub();
  if (!cards.length) return null;
  // Past periods unlock the cycle analyses at once: offered while the cycle row still waits for periods.
  const history = asksForCycles(variant) && cards.includes('cycle') && cyclesMissing(summary) > 0;
  return (
    <section className={clsx('nb-card anh-shelf', checklist && 'is-checklist')} aria-labelledby="anh-pending-title">
      <header className="anh-shelf-head">
        <h3 id="anh-pending-title" className="anh-shelf-title">
          {t(checklist ? 'checklist.title' : 'pending.title')}
        </h3>
        <p className="anh-shelf-sub">{t(checklist ? 'checklist.sub' : 'pending.sub')}</p>
      </header>
      <ul className="anh-rows">
        {cards.map((card) => {
          const m = CARD_META[card];
          return (
            <ShelfRow
              key={card}
              title={t(`${m.ns}.title`)}
              icon={m.icon}
              tone={m.tone}
              body={pendingText(card, summary, variant, t, num)}
              href={m.href}
              pilotKey={m.pilotKey}
            />
          );
        })}
      </ul>
      {history || onLog ? (
        <div className="anh-shelf-actions">
          {history ? (
            <Link href="/analysis?tab=history" className="anh-shelf-link" {...pilot('analysis.history-add')}>
              <Icon name="calendar" size={15} strokeWidth={2} />
              {t('checklist.history')}
            </Link>
          ) : null}
          {onLog ? (
            <PrimaryButton icon="plus" block={false} onClick={onLog} {...pilot('analysis.log')}>
              {t('empty.cta')}
            </PrimaryButton>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}

/**
 * «با پلاس»: the Plus analyses a free user doesn't have, one row each, and ONE unlock button for the lot —
 * not a paywall card per analysis.
 */
export function LockedShelf({ cards }: { cards: readonly HubCardKey[] }) {
  const { t } = useHub();
  const tPlus = useTranslations('plus.gate');
  const router = useRouter();
  if (!cards.length) return null;
  return (
    <section className="nb-card anh-shelf is-plus" aria-labelledby="anh-plus-title">
      <header className="anh-shelf-head">
        <h3 id="anh-plus-title" className="anh-shelf-title">
          {t('plus.title')}
          <PlusBadge label={tPlus('label')} />
        </h3>
        <p className="anh-shelf-sub">{t('plus.sub')}</p>
      </header>
      <ul className="anh-rows">
        {cards.map((card) => {
          const m = CARD_META[card];
          return <ShelfRow key={card} title={t(`${m.ns}.title`)} icon={m.icon} tone={m.tone} body={lockedText(card, t)} />;
        })}
      </ul>
      <button type="button" className="an-unlock anh-unlock" onClick={() => router.push('/plus')}>
        <Icon name="lock" size={15} strokeWidth={2} />
        {t('unlock')}
        <span className="sr-only">{tPlus('lockedText')}</span>
      </button>
    </section>
  );
}
