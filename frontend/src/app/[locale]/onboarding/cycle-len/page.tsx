import { setRequestLocale } from 'next-intl/server';

import { CycleLengthStep } from '@/screens/onboarding-flow';

import { RouteMessages } from '../../../RouteMessages';

interface Props { params: Promise<{ locale: string }> }

/** `/onboarding/cycle-len` — period and cycle length, the screen before the last period (`/onboarding/cycle`). */
export default async function CycleLenRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="onboardingCycleLength">
      <CycleLengthStep />
    </RouteMessages>
  );
}
