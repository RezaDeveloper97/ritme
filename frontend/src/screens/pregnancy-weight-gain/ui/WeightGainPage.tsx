'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useEffect, useRef, useState } from 'react';

import {
  TERM_WEEK,
  WEIGHT_LIMITS,
  checkWeightGain,
  gainRangeAt,
  usePregnancyToday,
  type WeightGainCheck,
  type WeightGainGuide,
  type WeightGainStatus,
  weightGainGuide,
} from '@/entities/pregnancy';
import { useUserProfile } from '@/entities/user';
import { type Locale, useRouter } from '@/shared/i18n';
import { formatDecimal, formatNumber } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import {
  Card,
  IconCircle,
  type IconName,
  InfoNote,
  LocaleNumberField,
  ScreenHeader,
  SkyLayer,
  StatusPill,
  Switch,
  type Tone,
} from '@/shared/ui';
import '@/shared/ui/styles/ptool.css';

/*
 * «وزن مجاز بارداری» (`/pregnancy/weight-gain`, tool `weight_gain`, goose 00152). From height and pre-pregnancy weight
 * it shows the BMI band, the total healthy gain for the pregnancy (IOM 2009, entities/pregnancy weight-gain), the weekly
 * rate for the 2nd–3rd trimester and — with the current weight and week — where she is on the curve, drawn as a band
 * (Mobbin: Noom's weight chart with a goal range). Inputs are prefilled from the profile and the pregnancy week and are
 * never saved or sent (§11): the screen is a calculator. Copy stays calm and points to the doctor or midwife.
 */

const STATUS_LOOK: Record<WeightGainStatus, { tone: Tone; icon: IconName }> = {
  below: { tone: 'warm', icon: 'info' },
  within: { tone: 'success', icon: 'checkCircle' },
  above: { tone: 'warm', icon: 'info' },
};

const clampIn = (v: number | undefined, [min, max]: readonly [number, number]) =>
  v !== undefined && v >= min && v <= max ? v : undefined;

export function WeightGainPage() {
  const t = useTranslations('pregnancyTools.weight');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const health = useUserProfile().data?.health ?? null;
  const today = usePregnancyToday().data ?? null;

  const [height, setHeight] = useState<number | undefined>();
  const [pre, setPre] = useState<number | undefined>();
  const [current, setCurrent] = useState<number | undefined>();
  const [week, setWeek] = useState<number | undefined>();
  const [twins, setTwins] = useState(false);

  // Prefill once from what the app already knows; the user's own edits always win.
  const filled = useRef({ profile: false, week: false });
  useEffect(() => {
    if (filled.current.profile || !health) return;
    filled.current.profile = true;
    if (health.height) setHeight((h) => h ?? Math.round(health.height ?? 0));
    if (health.weight) setPre((w) => w ?? Math.round(health.weight ?? 0));
  }, [health]);
  useEffect(() => {
    if (filled.current.week || !today) return;
    filled.current.week = true;
    setWeek((w) => w ?? today.age.weeks);
  }, [today]);

  const h = clampIn(height, WEIGHT_LIMITS.heightCm);
  const p = clampIn(pre, WEIGHT_LIMITS.weightKg);
  const c = clampIn(current, WEIGHT_LIMITS.weightKg);
  const w = clampIn(week, [0, 42]);
  const guide = h !== undefined && p !== undefined ? weightGainGuide(p, h, twins) : null;
  const check = guide && p !== undefined && c !== undefined && w !== undefined ? checkWeightGain(guide, p, c, w) : null;

  return (
    <div className="view ptool-page">
      <SkyLayer />
      <div className="scroll ptool-scroll">
        <ScreenHeader title={t('title')} subtitle={t('subtitle')} onBack={() => router.back('/services')} backLabel={t('back')} />
        <div className="ptool-body">
          <Card as="section" className="ptool-form" aria-label={t('formLabel')}>
            <div className="ptool-form-grid">
              <LocaleNumberField
                label={t('height')}
                locale={locale}
                value={height}
                onChange={setHeight}
                max={WEIGHT_LIMITS.heightCm[1]}
                placeholder={t('heightPh')}
                pilot={pilot('weight.height', 'text')}
              />
              <LocaleNumberField
                label={t('pre')}
                locale={locale}
                value={pre}
                onChange={setPre}
                max={WEIGHT_LIMITS.weightKg[1]}
                placeholder={t('kgPh')}
                pilot={pilot('weight.pre', 'text')}
              />
              <LocaleNumberField
                label={t('current')}
                locale={locale}
                value={current}
                onChange={setCurrent}
                max={WEIGHT_LIMITS.weightKg[1]}
                placeholder={t('kgPh')}
                pilot={pilot('weight.current', 'text')}
              />
              <LocaleNumberField
                label={t('week')}
                locale={locale}
                value={week}
                onChange={setWeek}
                max={42}
                placeholder={t('weekPh')}
                pilot={pilot('weight.week', 'text')}
              />
            </div>
            <div className="ptool-twins">
              <span id="weight-twins" className="ptool-twins-label">
                {t('twins')}
              </span>
              <Switch checked={twins} onCheckedChange={setTwins} labelledBy="weight-twins" pilot={pilot('weight.twins')} />
            </div>
            <p className="ptool-form-hint">{t('formHint')}</p>
          </Card>
          {guide ? <GuideCard guide={guide} twins={twins} /> : null}
          {guide && check && w !== undefined ? <CheckCard guide={guide} check={check} week={w} /> : null}
          <InfoNote className="ptool-note">{t('disclaimer')}</InfoNote>
        </div>
      </div>
    </div>
  );
}

function GuideCard({ guide, twins }: { guide: WeightGainGuide; twins: boolean }) {
  const t = useTranslations('pregnancyTools.weight');
  const locale = useLocale() as Locale;
  const d = (v: number) => formatDecimal(v, locale);
  return (
    <Card as="section" className="ptool-result" aria-live="polite">
      <div className="ptool-result-head">
        <IconCircle icon="scale" tone="data" size="lg" />
        <div className="ptool-result-text">
          <h2 className="ptool-result-title">{t(`band.${guide.band}`)}</h2>
          <p className="ptool-result-body">{t('bmi', { bmi: d(guide.bmi) })}</p>
        </div>
      </div>
      <dl className="ptool-facts">
        <div className="ptool-fact">
          <dt>{twins ? t('totalTwins') : t('total')}</dt>
          <dd>{t('kgRange', { min: d(guide.total.min), max: d(guide.total.max) })}</dd>
        </div>
        {guide.weekly ? (
          <div className="ptool-fact">
            <dt>{t('weekly')}</dt>
            <dd>{t('kgRange', { min: d(guide.weekly.min), max: d(guide.weekly.max) })}</dd>
          </div>
        ) : null}
      </dl>
    </Card>
  );
}

function CheckCard({ guide, check, week }: { guide: WeightGainGuide; check: WeightGainCheck; week: number }) {
  const t = useTranslations('pregnancyTools.weight');
  const locale = useLocale() as Locale;
  const d = (v: number) => formatDecimal(v, locale);
  const look = STATUS_LOOK[check.status];
  return (
    <Card as="section" className="ptool-result" aria-live="polite">
      <div className="ptool-result-head">
        <div className="ptool-result-text">
          <StatusPill tone={look.tone} icon={look.icon}>
            {t(`status.${check.status}.pill`)}
          </StatusPill>
          <h2 className="ptool-result-title">
            {t('gained', { kg: d(Math.abs(check.gained)), sign: check.gained < 0 ? 'lost' : 'gained' })}
          </h2>
          <p className="ptool-result-body">
            {t('rangeAt', { week: formatNumber(week, locale), min: d(check.range.min), max: d(check.range.max) })}
          </p>
        </div>
      </div>
      <GainChart guide={guide} week={week} gained={check.gained} />
      <p className="ptool-result-body">{t(`status.${check.status}.body`)}</p>
    </Card>
  );
}

/* The healthy band from week 0 to 40 with today's point. Geometry is data, so the SVG carries it directly. */
const W = 320;
const H = 150;
const PAD = { top: 10, bottom: 22, side: 8 };

function GainChart({ guide, week, gained }: { guide: WeightGainGuide; week: number; gained: number }) {
  const t = useTranslations('pregnancyTools.weight');
  const locale = useLocale() as Locale;
  const weeks = Array.from({ length: TERM_WEEK / 2 + 1 }, (_, i) => i * 2);
  const yMax = Math.max(guide.total.max, gained, 1) + 2;
  const yMin = Math.min(0, gained) - 1;
  const x = (wk: number) => PAD.side + ((W - 2 * PAD.side) * Math.min(wk, TERM_WEEK)) / TERM_WEEK;
  const y = (kg: number) => PAD.top + ((H - PAD.top - PAD.bottom) * (yMax - kg)) / (yMax - yMin);
  const upper = weeks.map((wk) => `${x(wk)},${y(gainRangeAt(guide, wk).max)}`);
  const lower = weeks
    .slice()
    .reverse()
    .map((wk) => `${x(wk)},${y(gainRangeAt(guide, wk).min)}`);
  return (
    <figure className="ptool-chart-wrap">
      <svg viewBox={`0 0 ${W} ${H}`} className="ptool-chart" role="img" aria-label={t('chartLabel')}>
        <line className="ptool-chart-axis" x1={PAD.side} x2={W - PAD.side} y1={y(0)} y2={y(0)} />
        <polygon className="ptool-chart-band" points={[...upper, ...lower].join(' ')} />
        <line className="ptool-chart-now" x1={x(week)} x2={x(week)} y1={PAD.top} y2={H - PAD.bottom} />
        <circle className="ptool-chart-dot" cx={x(week)} cy={y(gained)} r={6} />
        {[0, 13, 27, TERM_WEEK].map((wk) => (
          <text key={wk} className="ptool-chart-label" x={x(wk)} y={H - 6} textAnchor="middle">
            {formatNumber(wk, locale)}
          </text>
        ))}
      </svg>
      <figcaption className="ptool-chart-caption">{t('chartCaption')}</figcaption>
    </figure>
  );
}
