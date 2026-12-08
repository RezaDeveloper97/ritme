import { NextIntlClientProvider } from 'next-intl';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';

import type { ContentLanguage } from '@/shared/i18n';

import fa from '../../../messages/fa.json';
import { ContentLanguageChips, pickLanguages, usedLanguages } from './ContentLanguagePicker';
import { TranslatableInputs } from './TranslatableField';

const languages: ContentLanguage[] = [
  { code: 'en', name: 'English', english_name: 'English', direction: 'ltr', is_default: false },
  { code: 'fa', name: 'فارسی', english_name: 'Persian', direction: 'rtl', is_default: true },
  { code: 'ar', name: 'العربية', english_name: 'Arabic', direction: 'rtl', is_default: false },
  { code: 'tr', name: 'Türkçe', english_name: 'Turkish', direction: 'ltr', is_default: false },
];

const wrap = (node: React.ReactNode) =>
  renderToStaticMarkup(
    <NextIntlClientProvider locale="fa" messages={fa} timeZone="Asia/Tehran">
      {node}
    </NextIntlClientProvider>,
  );

describe('ContentLanguageChips', () => {
  it('always shows the default language and offers only the rest', () => {
    const html = wrap(<ContentLanguageChips label="زبان‌ها" value={['ar']} onChange={() => undefined} languages={languages} />);
    expect(html).toContain('data-lang="fa"');
    expect(html).toContain('data-lang="ar"');
    expect(html).not.toContain('data-lang="en"');
    expect(html).toContain('<option value="en">');
    expect(html).toContain('<option value="tr">');
    expect(html).not.toContain('<option value="ar">');
    expect(html).not.toContain('<option value="fa">');
  });
});

describe('TranslatableInputs only', () => {
  it('renders the default plus the chosen languages', () => {
    const html = wrap(
      <TranslatableInputs name="title" label="عنوان" value={{}} onChange={() => undefined} languages={languages} only={['tr']} />,
    );
    expect(html.match(/<input[^>]*>/g)).toHaveLength(2);
    expect(html).toContain('lang="fa"');
    expect(html).toContain('lang="tr"');
  });
});

describe('usedLanguages / pickLanguages', () => {
  it('finds the non-default languages with text', () => {
    expect(usedLanguages('fa', { fa: 'a', en: ' ' }, { ar: 'x' }, { tr: 'y', fa: 'b' })).toEqual(['ar', 'tr']);
  });
  it('drops languages that were removed', () => {
    expect(pickLanguages({ fa: 'a', en: 'b', ar: 'c' }, 'fa', ['ar'])).toEqual({ fa: 'a', ar: 'c' });
    expect(pickLanguages({ fa: 'a', en: 'b' }, undefined, [])).toEqual({ fa: 'a', en: 'b' });
  });
});
