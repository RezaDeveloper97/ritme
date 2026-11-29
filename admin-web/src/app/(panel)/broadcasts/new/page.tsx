import type { Metadata } from 'next';
import { getTranslations } from 'next-intl/server';

import { BroadcastFormScreen } from '@/screens/broadcasts';

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('broadcasts');
  return { title: t('new') };
}

export default function NewBroadcastPage() {
  return <BroadcastFormScreen />;
}
