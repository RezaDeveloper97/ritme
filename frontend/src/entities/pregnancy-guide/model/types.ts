/*
 * «ابزارهای بارداری» of «خدمات» → «ابزارها» (goose 00152): admin content read from the catalog — baby names
 * (`baby_names`), the food check (`pregnancy_foods`) and the hospital bag (`birth_bag_items`). Content only: the
 * user's own picks (favourite names, packed items) stay on this device (./picks.ts), as codes.
 */

export const NAME_GENDERS = ['girl', 'boy'] as const;
export type NameGender = (typeof NAME_GENDERS)[number];

export const NAME_ORIGINS = ['persian', 'arabic', 'turkish', 'kurdish', 'hebrew', 'syriac', 'greek'] as const;
export type NameOrigin = (typeof NAME_ORIGINS)[number] | 'other';

export interface BabyName {
  code: string;
  name: string;
  meaning: string | null;
  gender: NameGender;
  origin: NameOrigin;
}

export const FOOD_VERDICTS = ['safe', 'limit', 'avoid'] as const;
export type FoodVerdict = (typeof FOOD_VERDICTS)[number];

export const FOOD_CATEGORIES = ['dairy', 'meat_egg', 'seafood', 'drinks', 'fruit_veg', 'herbal', 'other'] as const;
export type FoodCategory = (typeof FOOD_CATEGORIES)[number];

export interface PregnancyFood {
  code: string;
  title: string;
  body: string | null;
  verdict: FoodVerdict;
  category: FoodCategory;
}

export const BAG_LISTS = ['documents', 'mother', 'baby', 'companion'] as const;
export type BagList = (typeof BAG_LISTS)[number];

export interface BagItem {
  code: string;
  title: string;
  list: BagList;
}
