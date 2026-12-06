import { redirect } from 'next/navigation';

interface Props { params: Promise<{ locale: string }> }

/** Legacy step, merged into the lengths screen `/onboarding/cycle-len`; kept so old links and resume markers land. */
export default async function CycleDurationRoute({ params }: Props) {
  const { locale } = await params;
  redirect(`/${locale}/onboarding/cycle-len`);
}
