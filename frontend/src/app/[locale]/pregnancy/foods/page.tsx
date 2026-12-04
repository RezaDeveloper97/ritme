import { setRequestLocale } from 'next-intl/server';

import { PregnancyFoodsPage } from '@/screens/pregnancy-foods';

import { RouteMessages } from '../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

/** `/pregnancy/foods` — «این رو بخورم؟» (tool `food_check`) of «خدمات» → «ابزارها». Back header, no nav. */
export default async function PregnancyFoodsRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="pregnancyFoods">
      <PregnancyFoodsPage />
    </RouteMessages>
  );
}
