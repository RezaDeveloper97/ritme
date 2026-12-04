import { setRequestLocale } from 'next-intl/server';

import { HospitalBagPage } from '@/screens/pregnancy-hospital-bag';

import { RouteMessages } from '../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

/** `/pregnancy/hospital-bag` — «ساک بیمارستان و سیسمونی» (tool `birth_bag`) of «خدمات» → «ابزارها». Back header, no nav. */
export default async function HospitalBagRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="pregnancyHospitalBag">
      <HospitalBagPage />
    </RouteMessages>
  );
}
