import { setRequestLocale } from 'next-intl/server';

import { PmsScreenPage } from '@/screens/pms-screen';

import { RouteMessages } from '../../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

/** `/programs/pmdd/screen` — «تست PMS و PMDD» (tool `pms_test` of «خدمات» → «ابزارها»). A flow: no bottom nav. */
export default async function ProgramsPmddScreenRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="programsPmsScreen">
      <PmsScreenPage />
    </RouteMessages>
  );
}
