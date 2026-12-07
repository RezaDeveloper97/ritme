import { setRequestLocale } from 'next-intl/server';
import { Suspense } from 'react';

import { PaywallPage } from '@/screens/plus-paywall';

import { RouteMessages } from '../../RouteMessages';
import '@/shared/ui/styles/plus.css';

interface Props {
  params: Promise<{ locale: string }>;
}

/**
 * `/plus` — ریتمی پلاس: plan choice first, then the free-vs-plus benefits (B-N2-07, nbl_Prem_Paywall +
 * nbl_Prem_Plans). Reads ?plan= via useSearchParams.
 */
export default async function PlusRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  // useSearchParams bails out of prerendering unless it sits under a suspense boundary.
  return (
    <RouteMessages route="plusPaywall">
      <Suspense>
        <PaywallPage />
      </Suspense>
    </RouteMessages>
  );
}
