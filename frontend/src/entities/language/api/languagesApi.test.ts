import { describe, expect, it } from 'vitest';

import { FALLBACK_LANGUAGES, parseLanguages } from './languagesApi';

describe('parseLanguages', () => {
  it('maps the rows and marks the default', () => {
    const out = parseLanguages({
      default: 'fa',
      languages: [
        { code: 'fa', name: 'فارسی', english_name: 'Persian', direction: 'rtl', is_default: false },
        { code: 'ar', name: 'العربية', english_name: 'Arabic', direction: 'rtl', is_default: false },
      ],
    });
    expect(out).toEqual([
      { code: 'fa', name: 'فارسی', englishName: 'Persian', direction: 'rtl', isDefault: true },
      { code: 'ar', name: 'العربية', englishName: 'Arabic', direction: 'rtl', isDefault: false },
    ]);
  });

  it('falls back to the bundled locales for a malformed or empty payload', () => {
    expect(parseLanguages(undefined)).toBe(FALLBACK_LANGUAGES);
    expect(parseLanguages({ default: 'fa' })).toBe(FALLBACK_LANGUAGES);
    expect(parseLanguages({ languages: 'nope' })).toBe(FALLBACK_LANGUAGES);
    expect(parseLanguages({ languages: [] })).toBe(FALLBACK_LANGUAGES);
  });

  it('drops a row without a code and reads an unknown direction as ltr', () => {
    const out = parseLanguages({ languages: [{ name: 'x' }, { code: 'de', name: 'Deutsch', direction: 'sideways' }] });
    expect(out).toEqual([{ code: 'de', name: 'Deutsch', englishName: '', direction: 'ltr', isDefault: false }]);
  });
});
