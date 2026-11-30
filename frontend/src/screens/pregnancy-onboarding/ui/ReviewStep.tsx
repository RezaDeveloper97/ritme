'use client';

import { useLocale, useTranslations } from 'next-intl';

import type { DatingPreview } from '@/entities/pregnancy';
import { type Locale } from '@/shared/i18n';
import { formatDayMonth, formatLongDate, fromApiDate } from '@/shared/lib/date';
import { Card, Skeleton, SkeletonGroup } from '@/shared/ui';

import { SETUP_CONDITION_NONE, type SetupHistory } from '../model/setup';
import '@/shared/ui/styles/onb.css';
import '@/shared/ui/styles/pgn.css';

type DynT = (key: string) => string;

/** The dating the server computed from the answers (`dating-preview`): age, due date, confidence, basis. */
function DatingCard({ preview, loading, failed }: { preview: DatingPreview | undefined; loading: boolean; failed: boolean }) {
  const t = useTranslations('pregnancyV2');
  const loc = useLocale() as Locale;

  if (failed)
    return (
      <p role="alert" className="onb2-error">
        {t('setup.previewError')}
      </p>
    );
  if (loading || !preview)
    return (
      <SkeletonGroup label={t('setup.calculating')} className="pgn-skel">
        <Skeleton shape="card" className="pgn-skel-hero" />
      </SkeletonGroup>
    );

  const { copy } = preview;
  const level = preview.confidence.level;
  const levelText = level ? t(`common.confidence.levels.${level}`) : null;
  // Admin copy (`pregnancy_setup/result`) first, the bundle as the fallback.
  const confidence = levelText
    ? copy.confidence
      ? copy.confidence.replace('{confidence}', levelText)
      : t('common.confidence.label', { level: levelText })
    : null;
  const range =
    preview.rangeLabel ??
    (preview.range
      ? t('setup.usualRange', {
          from: formatDayMonth(fromApiDate(preview.range.from), loc),
          to: formatDayMonth(fromApiDate(preview.range.to), loc),
        })
      : null);
  const detail = [range, preview.basis].filter(Boolean).join(' ');
  const due = preview.dueDateLabel ?? formatLongDate(fromApiDate(preview.dueDate), loc);

  return (
    <Card as="section" className="pgn-result" aria-live="polite">
      <span className="pgn-caption">{copy.lead ?? t('setup.resultLead')}</span>
      <span className="pgn-display is-lg">{t('common.age', { weeks: preview.age.weeks, days: preview.age.days })}</span>
      <span className="pgn-result-line">
        {copy.suffix ?? t('setup.resultTail')} · {copy.dueLabel ?? t('common.dueDate')} {due}
      </span>
      {confidence && <span className="pgn-opill nb-tone-warm">{confidence}</span>}
      {detail && <p className="pgn-caption">{detail}</p>}
      <p className="pgn-caption">{t('common.estimateNote')}</p>
    </Card>
  );
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="onb2-ready-row">
      <span className="onb2-dot is-brand" aria-hidden />
      <span className="onb2-ready-label">{label}</span>
      <b className="onb2-ready-value">{value}</b>
    </div>
  );
}

/** What the user told us in the optional history step; nothing given → one «ثبت نشده» line. */
function HistoryCard({ history }: { history: SetupHistory | null }) {
  const t = useTranslations('pregnancyV2');
  const tp = useTranslations('pregnancy') as unknown as DynT;
  const sep = t('common.separator');

  const past = [history?.miscarriage ? t('setup.miscarriage') : null, history?.highRisk ? t('setup.highRisk') : null].filter(
    (v): v is string => v != null,
  );
  const conditions = (history?.conditions ?? []).map((c) =>
    c === SETUP_CONDITION_NONE ? t('setup.conditionNone') : tp(`onboarding.conditions.${c}`),
  );
  const blood = [
    history?.bloodType ?? null,
    history?.rhFactor ? (history.rhFactor === 'negative' ? t('setup.rhNegative') : t('setup.rhPositive')) : null,
  ].filter((v): v is string => v != null);
  const empty = past.length === 0 && conditions.length === 0 && blood.length === 0;

  return (
    <section className="nb-card onb2-ready-card" aria-label={t('setup.reviewHistory')}>
      <h2 className="onb2-panel-title">{t('setup.reviewHistory')}</h2>
      {empty ? <p className="pgn-caption">{t('setup.reviewHistoryNone')}</p> : null}
      {past.length ? <Row label={t('setup.reviewPast')} value={past.join(sep)} /> : null}
      {conditions.length ? <Row label={t('setup.conditions')} value={conditions.join(sep)} /> : null}
      {blood.length ? <Row label={t('setup.bloodGroup')} value={blood.join(' ')} /> : null}
    </section>
  );
}

/**
 * Step 3/3 of `/pregnancy/setup`: everything the user entered, as the server
 * reads it, before «تأیید» saves it. `history` is null when the history step
 * was skipped.
 */
export function ReviewStep({
  preview,
  loading,
  failed,
  history,
}: {
  preview: DatingPreview | undefined;
  loading: boolean;
  failed: boolean;
  history: SetupHistory | null;
}) {
  return (
    <>
      <DatingCard preview={preview} loading={loading} failed={failed} />
      <HistoryCard history={history} />
    </>
  );
}
