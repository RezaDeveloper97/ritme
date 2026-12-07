import { setRequestLocale } from 'next-intl/server';

import { LegalPage } from '@/screens/about';

import { RouteMessages } from '../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
  searchParams: Promise<{ tab?: string | string[] }>;
}

/** `/legal?tab=terms|privacy` — the terms page without a session: the signup note «…قوانین و مقررات…» links here. */
export default async function LegalRoute({ params, searchParams }: Props) {
  const [{ locale }, { tab }] = await Promise.all([params, searchParams]);
  setRequestLocale(locale);
  return (
    <RouteMessages route="legal">
      <LegalPage initialTab={typeof tab === 'string' ? tab : 'terms'} basePath="/legal" backTo="/signup" />
    </RouteMessages>
  );
}
