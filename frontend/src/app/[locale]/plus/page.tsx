import { setRequestLocale } from 'next-intl/server';
import { Suspense } from 'react';

import { PlusPage } from '@/screens/plus-home';

import { RouteMessages } from '../../RouteMessages';
import '@/shared/ui/styles/plus.css';

interface Props {
  params: Promise<{ locale: string }>;
}

/**
 * `/plus` — ریتمی پلاس (B-N2-07): plans + benefits without a subscription; a member's subscription +
 * «اعتبار هوشمند» on one page (2026-12-07). Reads ?plan= / ?buy= via useSearchParams.
 */
export default async function PlusRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  // useSearchParams bails out of prerendering unless it sits under a suspense boundary.
  return (
    <RouteMessages route="plusPaywall">
      <Suspense>
        <PlusPage />
      </Suspense>
    </RouteMessages>
  );
}
