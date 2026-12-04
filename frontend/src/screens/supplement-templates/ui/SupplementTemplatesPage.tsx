'use client';

import { useLocale, useTranslations } from 'next-intl';

import { type SupplementTemplate, useSupplementTemplates } from '@/entities/care-reminder';
import { useLifeStage } from '@/entities/user';
import { type Locale, useRouter } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import {
  Card,
  EmptyState,
  IconCircle,
  InfoNote,
  ListGroup,
  ListRow,
  PrimaryButton,
  ScreenHeader,
  SecondaryButton,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
} from '@/shared/ui';
import './sup.css';

/*
 * «مکمل‌های من» (`/reminders/medication/templates`, tool `supplements` of «خدمات» → «ابزارها», goose 00147): the
 * supplement templates for the user's life mode (catalog `supplement_templates`, audiences). «افزودن یادآور» opens the
 * medication form prefilled (`?template=<code>&from=templates`) — nothing is saved until the user confirms there.
 * Mobbin reference: a card list with one primary action each (Medisafe / Apple Health «Medications»).
 */
export function SupplementTemplatesPage() {
  const t = useTranslations('care.supplements');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const stage = useLifeStage();
  const mode = stage.data?.mode ?? null;
  const query = useSupplementTemplates(mode, locale, !stage.isPending);

  let body;
  if (stage.isPending || query.isPending) {
    body = (
      <SkeletonGroup label={t('loading')} className="sup-skel">
        <Skeleton shape="card" />
        <Skeleton shape="card" />
        <Skeleton shape="card" />
      </SkeletonGroup>
    );
  } else if (query.isError) {
    body = (
      <EmptyState
        icon="capsule"
        title={t('loadError')}
        action={
          <PrimaryButton icon="refresh" loading={query.isFetching} onClick={() => void query.refetch()}>
            {t('retry')}
          </PrimaryButton>
        }
      />
    );
  } else if (!query.data?.length) {
    body = <EmptyState icon="capsule" title={t('empty')} />;
  } else {
    body = (
      <ul className="sup-list">
        {query.data.map((tpl) => (
          <TemplateCard key={tpl.code} template={tpl} />
        ))}
      </ul>
    );
  }

  return (
    <div className="view sup-page">
      <SkyLayer />
      <div className="scroll sup-scroll">
        <ScreenHeader title={t('title')} subtitle={t('subtitle')} onBack={() => router.back('/services')} backLabel={t('back')} />
        <div className="sup-body">
          {body}
          <ListGroup>
            <ListRow
              icon="pill"
              title={t('mine')}
              onClick={() => router.push('/reminders?tab=medications')}
              pilot={pilot('supplements.mine')}
            />
          </ListGroup>
          <InfoNote className="sup-note">{t('disclaimer')}</InfoNote>
        </div>
      </div>
    </div>
  );
}

function TemplateCard({ template }: { template: SupplementTemplate }) {
  const t = useTranslations('care.supplements');
  const tc = useTranslations('care');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const freq =
    template.everyDays === 1
      ? tc('frequencySummary.day')
      : tc('frequencySummary.days', { n: formatNumber(template.everyDays, locale) });
  const facts = [
    tc('doseLine', { amount: formatNumber(template.amount, locale), unit: tc(`doseUnits.${template.unit}`) }),
    freq,
    t('at', { time: formatNumber(template.time, locale) }),
    ...(template.meal ? [tc(`meals.${template.meal}`)] : []),
  ];
  return (
    <li>
      <Card className="sup-card">
        <div className="sup-head">
          <IconCircle icon={template.unit === 'capsule' ? 'capsule' : 'pill'} tone="data" size="lg" />
          <div className="sup-head-text">
            <h2 className="sup-title">{template.title}</h2>
            <p className="sup-facts">{facts.join(' · ')}</p>
          </div>
        </div>
        {template.why ? <p className="sup-why">{template.why}</p> : null}
        {template.note ? <p className="sup-tip">{template.note}</p> : null}
        <SecondaryButton
          icon="plus"
          onClick={() => router.push(`/reminders/medication/new?template=${encodeURIComponent(template.code)}&from=templates`)}
          {...pilot(`supplements.add:${template.code}`)}
        >
          {t('add')}
        </SecondaryButton>
      </Card>
    </li>
  );
}
