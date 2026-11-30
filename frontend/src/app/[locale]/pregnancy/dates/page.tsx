import { setRequestLocale } from 'next-intl/server';

import { PregnancyDatesPage } from '@/screens/pregnancy-dates';

import { RouteMessages } from '../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

export default async function PregnancyDatesRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="pregnancyDates">
      <PregnancyDatesPage />
    </RouteMessages>
  );
}
