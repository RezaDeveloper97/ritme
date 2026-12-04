import { setRequestLocale } from 'next-intl/server';
import { Suspense } from 'react';

import { AssistantDeptPage } from '@/screens/assistant-dept';

import { RouteMessages } from '../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string; dept: string }>;
  searchParams: Promise<{ ask?: string }>;
}

/** `/assistant/[dept]` — a new chat with the department's character; `?ask=lab` pre-fills the lab «ask the assistant» question. */
export default async function AssistantDeptPageRoute({ params, searchParams }: Props) {
  const { locale, dept } = await params;
  setRequestLocale(locale);
  const { ask } = await searchParams;
  return (
    <RouteMessages route="assistantDept">
      <Suspense>
        <AssistantDeptPage code={/^[a-z_]{1,32}$/.test(dept) ? dept : ""} ask={ask === "lab" ? "lab" : undefined} />
      </Suspense>
    </RouteMessages>
  );
}
