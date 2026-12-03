'use client';

import { useTranslations } from 'next-intl';
import { useState } from 'react';

import { usePregnancyProfile, useUpdatePregnancyProfile } from '@/entities/pregnancy';
import { OnbFrame } from '@/features/auth';
import { useRouter } from '@/shared/i18n';
import { today } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import {
  answersFromProfile,
  PregnancyDatingForm,
  pregnancyOnboardingBody,
  type PregnancyAnswers,
} from '@/widgets/pregnancy-dating';
import '@/shared/ui/styles/onb.css';

type ProfileData = NonNullable<ReturnType<typeof usePregnancyProfile>['data']>;

function DatesForm({ profile }: { profile: ProfileData['profile'] }) {
  const t = useTranslations('pregnancyV2.dates');
  const router = useRouter();
  const [answers, setAnswers] = useState<PregnancyAnswers>(() => answersFromProfile(profile, today()));
  const save = useUpdatePregnancyProfile();
  const body = pregnancyOnboardingBody(answers, today());

  return (
    <OnbFrame
      onBack={() => router.back('/pregnancy')}
      title={t('title')}
      subtitle={t('subtitle')}
      privacyNote={false}
      primary={{
        label: t('save'),
        disabled: !body || save.isPending,
        loading: save.isPending,
        pilot: pilot('preg.dates-save'),
        onClick: () => {
          if (!body) return;
          save.mutate(body, { onSuccess: () => router.back('/pregnancy') });
        },
      }}
    >
      <PregnancyDatingForm value={answers} onChange={setAnswers} pilotArea="preg.dates" />
      {save.isError && (
        <p className="onb2-error" role="alert">
          {t('saveError')}
        </p>
      )}
    </OnbFrame>
  );
}

/**
 * «ویرایش تاریخ بارداری» — `/pregnancy/dates`, from the due-date pill on Today. The same dating form as the
 * setup, filled with the basis in effect; saving re-dates the running pregnancy (`PUT /pregnancy/profile`) instead
 * of running the setup again (that wizard hands an active pregnancy back to `/pregnancy`).
 */
export function PregnancyDatesPage() {
  const router = useRouter();
  const profile = usePregnancyProfile();
  const data = profile.data;
  if (!data) {
    // Loading, or no pregnancy to re-date: the empty frame keeps the back arrow.
    return <OnbFrame onBack={() => router.back('/pregnancy')} privacyNote={false} />;
  }
  // Keyed by every dating field, so a refetch that lands after the first render with different dates
  // re-seeds the form instead of leaving a stale one (an identical refetch keeps the user's edits).
  const p = data.profile;
  const key = [p.ageSource, p.lmpDate, p.ultrasoundDate, p.ultrasoundWeeks, p.ultrasoundDays, p.manualWeeks, p.manualDays, p.estimatedDueDate].join('|');
  return <DatesForm key={key} profile={p} />;
}
