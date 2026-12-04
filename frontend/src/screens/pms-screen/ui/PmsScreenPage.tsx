'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import {
  PMS_RATINGS,
  type PmsAnswers,
  type PmsRating,
  type PmsScreenItem,
  type PmsScreenResult,
  pmsNeedsSupport,
  pmsScreenResult,
  usePmsScreenItems,
} from '@/entities/condition';
import { type Locale, useRouter } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import {
  Card,
  EmptyState,
  IconCircle,
  InfoNote,
  PrimaryButton,
  ProgressBar,
  RadioCardGroup,
  ScreenHeader,
  SecondaryButton,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
  type Tone,
  UrgentCard,
} from '@/shared/ui';
import './pms.css';

/*
 * «تست PMS و PMDD» (`/programs/pmdd/screen`, tool `pms_test` of «خدمات» → «ابزارها»). One question per step (Mobbin:
 * Headspace / Wysa check-ins): a progress bar, the question and four answer cards; picking one moves on. The result
 * card leads into the daily questionnaire (`/programs/pmdd`) and, for a moderate or PMDD result, to a doctor.
 * Privacy (§11): the answers live in this component only — never stored, sent or logged.
 */

const RESULT_LOOK: Record<PmsScreenResult, { icon: 'brain' | 'smile' | 'checkCircle'; tone: Tone }> = {
  pmdd: { icon: 'brain', tone: 'period' },
  pms: { icon: 'brain', tone: 'warm' },
  mild: { icon: 'smile', tone: 'brand' },
  none: { icon: 'checkCircle', tone: 'success' },
};

const FALLBACK_HOTLINES = ['1480', '123'] as const;

export function PmsScreenPage() {
  const t = useTranslations('conditions.pmsScreen');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const query = usePmsScreenItems(locale);
  const [step, setStep] = useState(0);
  const [answers, setAnswers] = useState<PmsAnswers>({});

  const items = query.data ?? [];
  const done = items.length > 0 && step >= items.length;

  let body;
  if (query.isPending) {
    body = (
      <SkeletonGroup label={t('loading')} className="pms-skel">
        <Skeleton width="short" />
        <Skeleton shape="card" className="pms-skel-card" />
      </SkeletonGroup>
    );
  } else if (query.isError || items.length === 0) {
    body = (
      <EmptyState
        icon="brain"
        title={t('loadError')}
        action={
          <PrimaryButton icon="refresh" loading={query.isFetching} onClick={() => void query.refetch()}>
            {t('retry')}
          </PrimaryButton>
        }
      />
    );
  } else if (done) {
    body = (
      <ResultCard
        items={items}
        answers={answers}
        onRestart={() => {
          setAnswers({});
          setStep(0);
        }}
      />
    );
  } else {
    const item = items[step];
    body = (
      <Question
        key={item.code}
        item={item}
        index={step}
        total={items.length}
        value={answers[item.code] ?? null}
        onAnswer={(r) => {
          setAnswers((a) => ({ ...a, [item.code]: r }));
          setStep((s) => s + 1);
        }}
        onPrev={step > 0 ? () => setStep((s) => s - 1) : undefined}
      />
    );
  }

  return (
    <div className="view pms-page">
      <SkyLayer />
      <div className="scroll pms-scroll">
        <ScreenHeader title={t('title')} subtitle={t('subtitle')} onBack={() => router.back('/services')} backLabel={t('back')} />
        <div className="pms-body">{body}</div>
      </div>
    </div>
  );
}

function Question({
  item,
  index,
  total,
  value,
  onAnswer,
  onPrev,
}: {
  item: PmsScreenItem;
  index: number;
  total: number;
  value: PmsRating | null;
  onAnswer: (r: PmsRating) => void;
  onPrev?: () => void;
}) {
  const t = useTranslations('conditions.pmsScreen');
  const locale = useLocale() as Locale;
  const n = (v: number) => formatNumber(v, locale);
  return (
    <>
      <ProgressBar
        value={index + 1}
        max={total}
        label={t('progress', { n: n(index + 1), total: n(total) })}
        valueText={t('progress', { n: n(index + 1), total: n(total) })}
        className="pms-progress"
      />
      <Card className="pms-q">
        <p className="pms-lead">{item.kind === 'impact' ? t('leadImpact') : t('lead')}</p>
        <h2 className="pms-q-title">{item.title}</h2>
      </Card>
      <RadioCardGroup
        label={item.title}
        value={value === null ? null : String(value)}
        onChange={(v) => onAnswer(Number(v) as PmsRating)}
        options={PMS_RATINGS.map((r) => ({ value: String(r), title: t(`rating.${r}`) }))}
        pilot={pilot(`pms.answer:${item.code}`, 'choice')}
        className="pms-options"
      />
      {onPrev ? (
        <SecondaryButton variant="text" onClick={onPrev} {...pilot('pms.prev')}>
          {t('prev')}
        </SecondaryButton>
      ) : (
        <InfoNote icon="lock" className="pms-note">
          {t('private')}
        </InfoNote>
      )}
    </>
  );
}

function ResultCard({ items, answers, onRestart }: { items: PmsScreenItem[]; answers: PmsAnswers; onRestart: () => void }) {
  const t = useTranslations('conditions.pmsScreen');
  const tp = useTranslations('conditions.pmdd');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const result = pmsScreenResult(items, answers);
  const look = RESULT_LOOK[result];
  const support = pmsNeedsSupport(result, answers);
  return (
    <>
      <Card className="pms-result" aria-live="polite">
        <IconCircle icon={look.icon} tone={look.tone} size="lg" />
        <p className="pms-result-cap">{t('resultCaption')}</p>
        <h2 className="pms-result-title">{t(`result.${result}.title`)}</h2>
        <p className="pms-result-body">{t(`result.${result}.body`)}</p>
      </Card>
      {support ? (
        <UrgentCard
          variant="note"
          title={tp('crisisTitle')}
          hotlines={FALLBACK_HOTLINES.map((number) => ({
            number,
            label: tp(`hotline.${number}`),
            display: formatNumber(Number(number), locale),
          }))}
          hotlinesLabel={tp('hotlinesLabel')}
        >
          {tp('crisisBody')}
        </UrgentCard>
      ) : null}
      <div className="pms-actions">
        {result !== 'none' ? (
          <PrimaryButton icon="calendar" onClick={() => router.push('/programs/pmdd')} {...pilot('pms.daily')}>
            {t('daily')}
          </PrimaryButton>
        ) : null}
        {result === 'pmdd' || result === 'pms' ? (
          <SecondaryButton icon="stetho" onClick={() => router.push('/services/doctors')} {...pilot('pms.doctor')}>
            {t('doctor')}
          </SecondaryButton>
        ) : null}
        <SecondaryButton variant="text" icon="refresh" onClick={onRestart} {...pilot('pms.restart')}>
          {t('restart')}
        </SecondaryButton>
      </div>
      <InfoNote className="pms-note">{t('disclaimer')}</InfoNote>
    </>
  );
}
