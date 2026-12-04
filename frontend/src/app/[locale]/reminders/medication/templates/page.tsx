import { setRequestLocale } from 'next-intl/server';

import { SupplementTemplatesPage } from '@/screens/supplement-templates';

import { RouteMessages } from '../../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
}

/** `/reminders/medication/templates` — «مکمل‌های من» (tool `supplements` of «خدمات» → «ابزارها»). Back header, no nav. */
export default async function SupplementTemplatesRoute({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  return (
    <RouteMessages route="supplementTemplates">
      <SupplementTemplatesPage />
    </RouteMessages>
  );
}
