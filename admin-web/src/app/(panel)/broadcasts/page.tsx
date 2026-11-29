import type { Metadata } from 'next';
import { getTranslations } from 'next-intl/server';

import { BroadcastsScreen } from '@/screens/broadcasts';

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('broadcasts');
  return { title: t('title') };
}

export default function BroadcastsPage() {
  return <BroadcastsScreen />;
}
