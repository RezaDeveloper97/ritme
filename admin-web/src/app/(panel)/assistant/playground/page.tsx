import type { Metadata } from 'next';
import { getTranslations } from 'next-intl/server';

import { PlaygroundScreen } from '@/screens/assistant-playground';

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('assistantPlayground');
  return { title: t('title') };
}

export default function Page() {
  return <PlaygroundScreen />;
}
