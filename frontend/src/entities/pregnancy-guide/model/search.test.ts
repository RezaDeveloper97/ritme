import { describe, expect, it } from 'vitest';

import { filterFoods, filterNames, foldSearch } from './search';
import type { BabyName, PregnancyFood } from './types';

const names: BabyName[] = [
  { code: 'g_yalda', name: 'یلدا', meaning: 'بلندترین شب سال', gender: 'girl', origin: 'syriac' },
  { code: 'g_ava', name: 'آوا', meaning: 'صدا، آواز', gender: 'girl', origin: 'persian' },
  { code: 'b_kian', name: 'کیان', meaning: 'پادشاهان', gender: 'boy', origin: 'persian' },
];

describe('foldSearch', () => {
  it('folds Arabic letters, alef forms and ZWNJ', () => {
    expect(foldSearch('يلدا')).toBe('یلدا');
    expect(foldSearch('كيان')).toBe('کیان');
    expect(foldSearch('آوا')).toBe('اوا');
    expect(foldSearch('می‌گو')).toBe('میگو');
    expect(foldSearch('  Ava ')).toBe('ava');
  });
});

describe('filterNames', () => {
  it('filters by gender, favourites and query over name and meaning', () => {
    const none = new Set<string>();
    expect(filterNames(names, 'girl', '', none).map((n) => n.code)).toEqual(['g_yalda', 'g_ava']);
    expect(filterNames(names, 'all', 'يلد', none).map((n) => n.code)).toEqual(['g_yalda']);
    expect(filterNames(names, 'all', 'اواز', none).map((n) => n.code)).toEqual(['g_ava']);
    expect(filterNames(names, 'favorites', '', new Set(['b_kian'])).map((n) => n.code)).toEqual(['b_kian']);
  });
});

describe('filterFoods', () => {
  const foods: PregnancyFood[] = [
    { code: 'shrimp', title: 'میگوی کاملاً پخته', body: null, verdict: 'safe', category: 'seafood' },
    { code: 'coffee', title: 'قهوه', body: 'کافئین', verdict: 'limit', category: 'drinks' },
  ];
  it('filters by category and title', () => {
    expect(filterFoods(foods, 'all', 'میگو').map((f) => f.code)).toEqual(['shrimp']);
    expect(filterFoods(foods, 'drinks', '').map((f) => f.code)).toEqual(['coffee']);
    expect(filterFoods(foods, 'drinks', 'میگو')).toEqual([]);
    expect(filterFoods(foods, 'all', 'کافئین'), 'the body is not searched').toEqual([]);
  });
});
