'use client';

import { useTranslations } from 'next-intl';

import type { ConditionGroup } from '../lib/conditions';

/** The label of a condition code (admin-web messages); a code with no label shows as itself. */
export function useConditionLabel() {
  const t = useTranslations('challenges.conditions');
  return (group: ConditionGroup, code: string): string => {
    // A server code is open-ended; `t.has` guards the cast.
    const key = `${group}.${code}` as 'modes.cycle';
    return t.has(key) ? t(key) : code;
  };
}
