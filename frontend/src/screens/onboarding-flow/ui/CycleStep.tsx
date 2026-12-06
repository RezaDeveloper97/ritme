'use client';

import { useTranslations } from 'next-intl';
import { useState } from 'react';

import { addDays, fromApiDate, toApiDate, today } from '@/shared/lib/date';
import { Checkbox } from '@/shared/ui';
import { MonthCalendar, OnbFrame } from '@/features/auth';

import { useSaveOnboardingStep } from '../api/onboarding';

import { clamp, PERIOD } from './cycle-ranges';
import { StepScreen, type StepContext } from './StepScreen';
import '@/shared/ui/styles/onb.css';

function CycleForm({ ctx }: { ctx: StepContext }) {
  const t = useTranslations('onboarding.flow');
  const save = useSaveOnboardingStep();
  const saved = ctx.state.cycle;
  const [lastPeriod, setLastPeriod] = useState<Date | null>(
    saved.last_period_start ? fromApiDate(saved.last_period_start) : null,
  );
  const [unsure, setUnsure] = useState(false);
  // The period length was answered on the previous screen; it only sizes the highlighted span here.
  const periodLen = clamp(saved.period_duration, PERIOD);
  const now = today();

  const canContinue = unsure || lastPeriod !== null;

  const submit = () => {
    if (!canContinue || save.isPending) return;
    // A date is logged as the user's own period (start + period length). «دقیق یادم نیست» sends null: no period,
    // and the one an earlier answer saved is removed.
    const lastPeriodStart = unsure || !lastPeriod ? null : toApiDate(lastPeriod);
    save.mutate({ step: 'cycle', body: { last_period_start: lastPeriodStart } }, { onSuccess: () => ctx.next() });
  };

  return (
    <OnbFrame
      progress={ctx.progress}
      onBack={ctx.back}
      onSkip={() => ctx.next()}
      title={t('cycle.title')}
      primary={{ label: t('continue'), onClick: submit, disabled: !canContinue, loading: save.isPending }}
    >
      <MonthCalendar
        label={t('cycle.title')}
        value={unsure ? null : lastPeriod}
        onChange={setLastPeriod}
        min={addDays(now, -365)}
        max={now}
        span={periodLen}
        disabled={unsure}
      />
      <Checkbox className="onb2-unsure" checked={unsure} onCheckedChange={setUnsure} label={t('cycle.unsure')} />
      {save.isError ? <p className="onb2-error" role="alert">{t('saveError')}</p> : null}
    </OnbFrame>
  );
}

/** nbl_Onb_Cycle — the last period's start (the lengths are the screen before, CycleLengthStep). */
export function CycleStep() {
  return <StepScreen step="cycle">{(ctx) => <CycleForm ctx={ctx} />}</StepScreen>;
}
