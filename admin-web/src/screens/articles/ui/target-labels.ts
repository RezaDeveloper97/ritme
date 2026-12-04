'use client';

import { useTranslations } from 'next-intl';

/** Labels of the audience and partner-phase codes the API sends (open-ended: an unknown code shows as itself). */
export function useArticleTargetLabel() {
  const t = useTranslations('articles');
  return (group: 'audiences' | 'partnerPhases', code: string): string => {
    // `t.has` guards the cast.
    const key = `${group}.${code}` as 'audiences.user';
    return t.has(key) ? t(key) : code;
  };
}
