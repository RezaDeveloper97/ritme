import { setRequestLocale } from 'next-intl/server';

import { PregnancyNamesPage } from '@/screens/pregnancy-names';

import { RouteMessages } from '../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

/** `/pregnancy/names` — «انتخاب اسم» (tool `baby_names`) of «خدمات» → «ابزارها». Back header, no nav. */
export default async function PregnancyNamesRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="pregnancyNames">
      <PregnancyNamesPage />
    </RouteMessages>
  );
}
