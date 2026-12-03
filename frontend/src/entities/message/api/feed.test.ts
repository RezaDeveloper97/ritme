import { describe, expect, it, vi } from 'vitest';

import { lookupAlertRowId } from './feed';

const page = (items: { id: number; rule_id: number; state: string }[], next: string | null) => ({ items, next_cursor: next });

describe('lookupAlertRowId', () => {
  it('pages past the old 3-page limit until it finds the active row', async () => {
    const fetchPage = vi.fn(async (cursor: string | undefined) => {
      const n = cursor ? Number(cursor) : 0;
      return n === 5 ? page([{ id: 99, rule_id: 7, state: 'active' }], '6') : page([{ id: n, rule_id: 1, state: 'active' }], String(n + 1));
    });
    await expect(lookupAlertRowId(7, fetchPage)).resolves.toBe(99);
    expect(fetchPage).toHaveBeenCalledTimes(6);
  });

  it('is null (done) only when every page was read without an active row', async () => {
    const fetchPage = vi.fn(async (cursor: string | undefined) =>
      cursor ? page([{ id: 2, rule_id: 7, state: 'acked' }], null) : page([], 'c'),
    );
    await expect(lookupAlertRowId(7, fetchPage)).resolves.toBeNull();
    expect(fetchPage).toHaveBeenCalledTimes(2);
  });

  it('throws when it runs out of pages, so the ack is not treated as done', async () => {
    const fetchPage = vi.fn(async () => page([], 'more'));
    await expect(lookupAlertRowId(7, fetchPage, 3)).rejects.toThrow('alert_row_lookup_incomplete');
    expect(fetchPage).toHaveBeenCalledTimes(3);
  });
});
