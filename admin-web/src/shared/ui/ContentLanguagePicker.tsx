'use client';

import { useTranslations } from 'next-intl';
import { useId } from 'react';

import { useContentLanguages, type ContentLanguage } from '@/shared/i18n';

import { Icon } from './Icon';
import type { Translations } from './TranslatableField';

export interface ContentLanguagePickerProps {
  /** Selected non-default language codes; the default language is always on. */
  value: readonly string[];
  onChange: (codes: string[]) => void;
  label: string;
  hint?: string;
}

/**
 * Lets the admin choose which content languages a record is written in: the
 * default language is fixed, the others are added from the active languages of
 * GET /api/v1/languages (never a hard-coded list) and can be removed again.
 * Pair it with `TranslatableField only={value}`.
 */
export function ContentLanguagePicker(props: ContentLanguagePickerProps) {
  const query = useContentLanguages();
  if (!query.data) return null;
  return <ContentLanguageChips {...props} languages={query.data.languages} />;
}

/** Presentational half, given the language rows. */
export function ContentLanguageChips({
  value,
  onChange,
  label,
  hint,
  languages,
}: ContentLanguagePickerProps & { languages: readonly ContentLanguage[] }) {
  const t = useTranslations('form');
  const id = useId();
  const ordered = [...languages].sort((a, b) => Number(b.is_default) - Number(a.is_default));
  const chosen = ordered.filter((l) => l.is_default || value.includes(l.code));
  const addable = ordered.filter((l) => !l.is_default && !value.includes(l.code));

  return (
    <div className="field">
      <span className="field-label" id={`${id}-label`}>
        {label}
      </span>
      <div className="flex flex-wrap items-center gap-2" role="group" aria-labelledby={`${id}-label`}>
        {chosen.map((lang) => (
          <span key={lang.code} className="lang-tag rounded-lg border px-2 py-1" data-lang={lang.code}>
            {lang.name}
            <span className="lang-code">{lang.code}</span>
            {lang.is_default ? (
              <span className="badge badge-brand">{t('default')}</span>
            ) : (
              <button
                type="button"
                className="btn btn-ghost btn-sm btn-icon"
                aria-label={t('removeLanguage', { name: lang.name })}
                onClick={() => onChange(value.filter((c) => c !== lang.code))}
              >
                <Icon name="close" />
              </button>
            )}
          </span>
        ))}
        {addable.length > 0 ? (
          <select
            className="input w-auto"
            aria-label={t('addLanguage')}
            value=""
            onChange={(e) => {
              if (e.target.value) onChange([...value, e.target.value]);
            }}
          >
            <option value="">+ {t('addLanguage')}</option>
            {addable.map((lang) => (
              <option key={lang.code} value={lang.code}>
                {lang.name} ({lang.code})
              </option>
            ))}
          </select>
        ) : null}
      </div>
      {hint ? <span className="field-hint">{hint}</span> : null}
    </div>
  );
}

/** Non-default codes that hold text in any of the given values (a saved record's languages). */
export function usedLanguages(defaultCode: string | undefined, ...values: Translations[]): string[] {
  const codes = new Set<string>();
  for (const v of values) {
    for (const [code, text] of Object.entries(v)) {
      if (code !== defaultCode && text.trim() !== '') codes.add(code);
    }
  }
  return [...codes];
}

/** Keeps only the default language and the chosen codes (everything while the default is unknown). */
export function pickLanguages(value: Translations, defaultCode: string | undefined, codes: readonly string[]): Translations {
  if (defaultCode === undefined) return value;
  return Object.fromEntries(Object.entries(value).filter(([code]) => code === defaultCode || codes.includes(code)));
}
