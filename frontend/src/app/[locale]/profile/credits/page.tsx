import { redirect } from 'next/navigation';

interface Props {
  params: Promise<{ locale: string }>;
}

/**
 * `/profile/credits` — «مصرف اعتبار» now lives on `/plus` with the subscription (2026-12-07); kept as a redirect
 * so an old link still lands on it.
 */
export default async function ProfileCreditsRoute({ params }: Props) {
  const { locale } = await params;
  redirect(`/${locale}/plus`);
}
