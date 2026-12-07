import { setRequestLocale } from 'next-intl/server';

import { PlusPage } from '@/screens/plus-home';

import { RouteMessages } from '../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

/** `/plus` — ریتمی پلاس: the paywall, or the member's subscription + «اعتبار هوشمند» (B-N2-07, 2026-12-07). */
export default async function PlusRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="plusPaywall">
      <PlusPage />
    </RouteMessages>
  );
}
