import { z } from 'zod';

import { apiClient } from '@/shared/api';

import type { Language } from '../model/types';

/** The compiled-in locales, shown until the request resolves and if it fails. */
export const FALLBACK_LANGUAGES: Language[] = [
  { code: 'fa', name: 'فارسی', englishName: 'Persian', direction: 'rtl', isDefault: true },
  { code: 'en', name: 'English', englishName: 'English', direction: 'ltr', isDefault: false },
];

const languageRowSchema = z.object({
  code: z.string().min(1),
  name: z.string().min(1),
  english_name: z.string().catch(''),
  direction: z.string().catch('ltr'),
  is_default: z.boolean().catch(false),
});

/**
 * `data` of GET /languages (boundary parser, CLAUDE.md §10). A row without a code or a name is dropped; a payload
 * with no usable row (malformed or empty) falls back to the bundled locales, so the picker is never empty.
 */
export function parseLanguages(raw: unknown): Language[] {
  const o = (typeof raw === 'object' && raw !== null ? raw : {}) as { default?: unknown; languages?: unknown };
  const fallbackDefault = typeof o.default === 'string' ? o.default : '';
  const languages: Language[] = [];
  for (const item of Array.isArray(o.languages) ? o.languages : []) {
    const parsed = languageRowSchema.safeParse(item);
    if (!parsed.success) continue;
    const row = parsed.data;
    languages.push({
      code: row.code,
      name: row.name,
      englishName: row.english_name,
      direction: row.direction === 'rtl' ? 'rtl' : 'ltr',
      isDefault: row.is_default || row.code === fallbackDefault,
    });
  }
  return languages.length > 0 ? languages : FALLBACK_LANGUAGES;
}

export async function fetchLanguages(): Promise<Language[]> {
  const { data } = await apiClient.get<{ data?: unknown }>('/languages');
  return parseLanguages(data?.data);
}
