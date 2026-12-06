'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import type { Locale } from '@/shared/i18n';
import { NumberStepper } from '@/shared/ui';
import { OnbFrame } from '@/features/auth';

import { useSaveOnboardingStep } from '../api/onboarding';

import { clamp, CYCLE, PERIOD } from './cycle-ranges';
import { StepScreen, type StepContext } from './StepScreen';
import '@/shared/ui/styles/onb.css';

function CycleLengthForm({ ctx }: { ctx: StepContext }) {
  const t = useTranslations('onboarding.flow');
  const locale = useLocale() as Locale;
  const save = useSaveOnboardingStep();
  const saved = ctx.state.cycle;
  const [periodLen, setPeriodLen] = useState(clamp(saved.period_duration, PERIOD));
  const [cycleLen, setCycleLen] = useState(clamp(saved.cycle_duration, CYCLE));

  const submit = () => {
    if (save.isPending) return;
    // Only the lengths: the cycle step keeps an absent last_period_start as it is (the next screen asks for it).
    save.mutate(
      { step: 'cycle', body: { period_duration: periodLen, cycle_duration: cycleLen } },
      { onSuccess: () => ctx.next() },
    );
  };

  return (
    <OnbFrame
      progress={ctx.progress}
      onBack={ctx.back}
      onSkip={() => ctx.next()}
      title={t('cycleLength.title')}
      primary={{ label: t('continue'), onClick: submit, loading: save.isPending }}
    >
      <NumberStepper
        boxed
        className="onb2-stepper"
        label={t('cycleLength.periodLabel')}
        description={t('cycleLength.periodDesc')}
        unit={t('unitDay')}
        value={periodLen}
        onChange={setPeriodLen}
        min={PERIOD.min}
        max={PERIOD.max}
        decrementLabel={t('decrease')}
        incrementLabel={t('increase')}
        locale={locale}
      />
      <NumberStepper
        boxed
        className="onb2-stepper"
        label={t('cycleLength.cycleLabel')}
        description={t('cycleLength.cycleDesc')}
        unit={t('unitDay')}
        value={cycleLen}
        onChange={setCycleLen}
        min={CYCLE.min}
        max={CYCLE.max}
        decrementLabel={t('decrease')}
        incrementLabel={t('increase')}
        locale={locale}
      />
      <p className="onb2-note">{t('cycleLength.note')}</p>
      {save.isError ? <p className="onb2-error" role="alert">{t('saveError')}</p> : null}
    </OnbFrame>
  );
}

/** Period and cycle length — its own screen before the last-period date (cycle / ttc goals). */
export function CycleLengthStep() {
  return <StepScreen step="cycleLength">{(ctx) => <CycleLengthForm ctx={ctx} />}</StepScreen>;
}
