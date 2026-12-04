import { describe, expect, it } from 'vitest';

import { babyNamesSchema, bagItemsSchema, pregnancyFoodsSchema } from './queries';

describe('pregnancy guide catalog parsers', () => {
  it('parses names, maps unknown origins to other and drops rows without a gender', () => {
    const list = babyNamesSchema.parse({
      items: [
        { code: 'g_ava', title: 'آوا', body: 'صدا', meta: { gender: 'girl', origin: 'persian' } },
        { code: 'b_x', title: 'X', body: null, meta: { gender: 'boy', origin: 'martian' } },
        { code: 'u_y', title: 'Y', meta: { gender: 'other' } },
      ],
    });
    expect(list).toEqual([
      { code: 'g_ava', name: 'آوا', meaning: 'صدا', gender: 'girl', origin: 'persian' },
      { code: 'b_x', name: 'X', meaning: null, gender: 'boy', origin: 'other' },
    ]);
  });

  it('parses foods and bag items, dropping malformed rows', () => {
    expect(
      pregnancyFoodsSchema.parse({
        items: [
          { code: 'coffee', title: 'Coffee', body: 'Max 200 mg', meta: { verdict: 'limit', category: 'drinks' } },
          { code: 'odd', title: 'Odd', meta: { verdict: 'maybe', category: 'drinks' } },
        ],
      }),
    ).toEqual([{ code: 'coffee', title: 'Coffee', body: 'Max 200 mg', verdict: 'limit', category: 'drinks' }]);
    expect(bagItemsSchema.parse({ items: [{ code: 'insurance', title: 'Card', meta: { list: 'documents' } }, { code: 'x' }] })).toEqual([
      { code: 'insurance', title: 'Card', list: 'documents' },
    ]);
    expect(bagItemsSchema.parse(null)).toEqual([]);
  });
});
