import { describe, expect, it } from 'vitest';

import { parseDone, toggleDone } from './done-store';

describe('suggestion done store', () => {
  it('reads only today’s ids', () => {
    const raw = JSON.stringify({ date: '2026-11-29', ids: [3, 7] });
    expect(parseDone(raw, '2026-11-29')).toEqual([3, 7]);
    expect(parseDone(raw, '2026-11-30')).toEqual([]);
  });

  it('treats missing or malformed values as nothing done', () => {
    expect(parseDone(null, '2026-11-29')).toEqual([]);
    expect(parseDone('not json', '2026-11-29')).toEqual([]);
    expect(parseDone(JSON.stringify({ date: '2026-11-29', ids: ['x', 2.5, 4] }), '2026-11-29')).toEqual([4]);
  });

  it('flips an id and drops a previous day', () => {
    const yesterday = JSON.stringify({ date: '2026-11-28', ids: [1] });
    expect(toggleDone(yesterday, '2026-11-29', 5)).toEqual({ date: '2026-11-29', ids: [5] });
    const today = JSON.stringify({ date: '2026-11-29', ids: [5] });
    expect(toggleDone(today, '2026-11-29', 5)).toEqual({ date: '2026-11-29', ids: [] });
  });
});
