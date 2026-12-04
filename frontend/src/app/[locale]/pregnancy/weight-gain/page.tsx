import { setRequestLocale } from 'next-intl/server';

import { WeightGainPage } from '@/screens/pregnancy-weight-gain';

import { RouteMessages } from '../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

/** `/pregnancy/weight-gain` — «وزن مجاز بارداری» (tool `weight_gain`) of «خدمات» → «ابزارها». Back header, no nav. */
export default async function WeightGainRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="pregnancyWeightGain">
      <WeightGainPage />
    </RouteMessages>
  );
}
