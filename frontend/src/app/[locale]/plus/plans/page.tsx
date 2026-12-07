import { redirect } from 'next/navigation';

interface Props {
  params: Promise<{ locale: string }>;
  searchParams: Promise<{ plan?: string | string[] }>;
}

/**
 * `/plus/plans` — the plan choice now opens `/plus` itself (plans first, then the benefits); kept as a redirect
 * so an old link, notification or app build still lands there with its `?plan=`.
 */
export default async function PlusPlansRoute({ params, searchParams }: Props) {
  const { locale } = await params;
  const { plan } = await searchParams;
  const id = Array.isArray(plan) ? plan[0] : plan;
  redirect(id && /^\d+$/.test(id) ? `/${locale}/plus?plan=${id}` : `/${locale}/plus`);
}
