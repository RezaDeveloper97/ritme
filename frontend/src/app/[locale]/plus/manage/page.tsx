import { redirect } from 'next/navigation';

interface Props {
  params: Promise<{ locale: string }>;
}

/**
 * `/plus/manage` — «اشتراک من» now lives on `/plus` with the credits (2026-12-07); kept as a redirect so an old
 * link, a notification or a renewal e-mail still lands on it.
 */
export default async function PlusManageRoute({ params }: Props) {
  const { locale } = await params;
  redirect(`/${locale}/plus`);
}
