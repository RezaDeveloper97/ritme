import { describe, expect, it } from 'vitest';

import { companionArticlesSchema } from './articles';

describe('companionArticlesSchema', () => {
  it('camel-cases a page and its cards', () => {
    const page = companionArticlesSchema.parse({
      phase: 'luteal',
      link_id: 7,
      partner_name: ' Sara ',
      partners: [{ link_id: 7, partner_name: 'Sara' }, { link_id: 9, partner_name: null }],
      for_phase: [{ id: 1, slug: 'a', title: 'A', excerpt: 'x', read_time_minutes: 4, image_url: null, category: null, published_at: '2026-12-01' }],
      items: [{ id: 2, slug: 'b', title: null }],
      meta: { current_page: 1, last_page: 3, per_page: 12, total: 30 },
    });
    expect(page.phase).toBe('luteal');
    expect(page.linkId).toBe(7);
    expect(page.partnerName).toBe('Sara');
    expect(page.partners).toEqual([
      { linkId: 7, partnerName: 'Sara' },
      { linkId: 9, partnerName: null },
    ]);
    expect(page.forPhase[0]).toEqual({
      id: 1, slug: 'a', title: 'A', excerpt: 'x', readTimeMinutes: 4, imageUrl: null, category: null, publishedAt: '2026-12-01',
    });
    expect(page.items[0]).toMatchObject({ id: 2, slug: 'b', title: null, excerpt: null, publishedAt: null });
    expect([page.page, page.lastPage, page.total]).toEqual([1, 3, 30]);
  });

  it('reads an unknown phase as general and malformed lists as empty', () => {
    const page = companionArticlesSchema.parse({ phase: 'ovulation', partners: 'x', for_phase: null, items: [{}], meta: null });
    expect(page.phase).toBe('general');
    expect(page.linkId).toBeNull();
    expect(page.partners).toEqual([]);
    expect(page.forPhase).toEqual([]);
    expect(page.items).toEqual([]);
    expect(page.lastPage).toBe(1);
  });
});
