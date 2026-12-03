import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';

import type { HealthLogInput } from '../model/types';
import { healthLogKeys, rollbackHealthLogDay } from './queries';

describe('rollbackHealthLogDay (a failed auto-save patch)', () => {
  const key = healthLogKeys.date('2026-12-01');

  it('restores the snapshot and refetches the day, so an overlapping successful patch comes back', () => {
    const qc = new QueryClient();
    const before = { log_date: '2026-12-01' } as HealthLogInput;
    qc.setQueryData(key, { log_date: '2026-12-01', notes: 'second patch saved' } as HealthLogInput);
    rollbackHealthLogDay(qc, key, before);
    expect(qc.getQueryData(key)).toEqual(before);
    expect(qc.getQueryState(key)?.isInvalidated).toBe(true);
  });

  it('a day that had no log rolls back to null and is refetched; other days are untouched', () => {
    const qc = new QueryClient();
    const other = healthLogKeys.date('2026-11-30');
    qc.setQueryData(other, { log_date: '2026-11-30' } as HealthLogInput);
    qc.setQueryData(key, { log_date: '2026-12-01' } as HealthLogInput);
    rollbackHealthLogDay(qc, key, null);
    expect(qc.getQueryData(key)).toBeNull();
    expect(qc.getQueryState(key)?.isInvalidated).toBe(true);
    expect(qc.getQueryState(other)?.isInvalidated).toBe(false);
  });
});
