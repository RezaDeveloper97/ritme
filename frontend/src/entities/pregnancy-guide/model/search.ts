import type { BabyName, FoodCategory, NameGender, PregnancyFood } from './types';

/**
 * Folds the spellings a search should treat alike: Arabic ي/ك → Persian ی/ک, hamza and alef forms, ZWNJ and
 * diacritics out, Latin lower-cased. «میگو» finds «میگوی کاملاً پخته»; «يلدا» finds «یلدا».
 */
export function foldSearch(value: string): string {
  return value
    .normalize('NFC')
    .toLowerCase()
    .replace(/[يى]/g, 'ی')
    .replace(/ك/g, 'ک')
    .replace(/[آأإ]/g, 'ا')
    .replace(/ة/g, 'ه')
    .replace(/[ً-ٰٟ‌‍‏]/g, '')
    .replace(/\s+/g, ' ')
    .trim();
}

export type NameFilter = 'all' | NameGender | 'favorites';

/** Names matching the filter chip and the query (name or meaning). */
export function filterNames(
  names: readonly BabyName[],
  filter: NameFilter,
  query: string,
  favorites: ReadonlySet<string>,
): BabyName[] {
  const q = foldSearch(query);
  return names.filter((n) => {
    if (filter === 'favorites' ? !favorites.has(n.code) : filter !== 'all' && n.gender !== filter) return false;
    if (!q) return true;
    return foldSearch(n.name).includes(q) || foldSearch(n.meaning ?? '').includes(q);
  });
}

/** Foods matching the category chip and the query (title only — the body would match too much). */
export function filterFoods(foods: readonly PregnancyFood[], category: FoodCategory | 'all', query: string): PregnancyFood[] {
  const q = foldSearch(query);
  return foods.filter((f) => (category === 'all' || f.category === category) && (!q || foldSearch(f.title).includes(q)));
}
