import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';

import type { TeenToday } from '../model/types';
import { teenKeys } from './keys';
import { rollbackTeenToday } from './queries';

// Only identity matters here: the helper never reads the fields.
const snapshot = { marker: 'before-first-write' } as unknown as TeenToday;
const afterSecond = { marker: 'second-write-succeeded' } as unknown as TeenToday;

describe('rollbackTeenToday (a failed optimistic write on the teen home)', () => {
  it('restores the snapshot and refetches, so a later successful write is not left hidden', () => {
    const qc = new QueryClient();
    qc.setQueryData(teenKeys.today(), afterSecond);
    rollbackTeenToday(qc, snapshot);
    expect(qc.getQueryData(teenKeys.today())).toEqual(snapshot);
    expect(qc.getQueryState(teenKeys.today())?.isInvalidated).toBe(true);
  });

  it('with no snapshot keeps the cache and still refetches', () => {
    const qc = new QueryClient();
    qc.setQueryData(teenKeys.today(), afterSecond);
    rollbackTeenToday(qc, undefined);
    expect(qc.getQueryData(teenKeys.today())).toEqual(afterSecond);
    expect(qc.getQueryState(teenKeys.today())?.isInvalidated).toBe(true);
  });
});
