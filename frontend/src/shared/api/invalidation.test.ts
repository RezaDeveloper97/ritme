import type { QueryClient } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';

import { alertKeys } from '@/entities/alert';
import { analysisKeys } from '@/entities/analysis';
import { articleKeys } from '@/entities/article';
import { careKeys } from '@/entities/care-reminder';
import { challengeKeys } from '@/entities/challenge';
import { cycleKeys } from '@/entities/cycle';
import { fertilityKeys } from '@/entities/fertility';
import { feedKeys, messageKeys } from '@/entities/message';
import { todoKeys } from '@/entities/todo';

import {
  ALERT_READER_ROOTS,
  CYCLE_DEPENDENT_ROOTS,
  invalidateAlertReaders,
  invalidateCycleDependents,
  invalidateMessages,
  MESSAGE_ROOT,
} from './invalidation';

describe('CYCLE_DEPENDENT_ROOTS', () => {
  it('equals the entity key factories` roots (shared cannot import them, so it is pinned here)', () => {
    const roots = CYCLE_DEPENDENT_ROOTS.map((r) => JSON.stringify(r));
    for (const all of [
      cycleKeys.all,
      fertilityKeys.all,
      analysisKeys.all,
      messageKeys.all,
      careKeys.all,
      ['period-status'],
      ['period-history'],
      articleKeys.cycleSection(),
      challengeKeys.all,
      todoKeys.all,
    ]) {
      expect(roots).toContain(JSON.stringify(all));
    }
    expect(roots).toHaveLength(10);
  });
});

describe('invalidateCycleDependents', () => {
  it('invalidates every root', () => {
    const invalidateQueries = vi.fn().mockResolvedValue(undefined);
    invalidateCycleDependents({ invalidateQueries } as unknown as QueryClient);
    expect(invalidateQueries.mock.calls.map(([arg]) => arg.queryKey)).toEqual(
      CYCLE_DEPENDENT_ROOTS.map((r) => [...r]),
    );
  });
});

describe('ALERT_READER_ROOTS', () => {
  it('equals the alerts inbox and home feed factory roots', () => {
    expect(ALERT_READER_ROOTS.map((r) => [...r])).toEqual([[...alertKeys.all], [...feedKeys.all]]);
  });

  it('does not reach the whole message root (the feed only, not mode)', () => {
    expect(ALERT_READER_ROOTS.map((r) => JSON.stringify(r))).not.toContain(JSON.stringify(messageKeys.all));
  });
});

describe('invalidateAlertReaders', () => {
  it('invalidates every alert-reading root', () => {
    const invalidateQueries = vi.fn().mockResolvedValue(undefined);
    invalidateAlertReaders({ invalidateQueries } as unknown as QueryClient);
    expect(invalidateQueries.mock.calls.map(([arg]) => arg.queryKey)).toEqual([['alerts'], ['message', 'feed']]);
  });
});

describe('MESSAGE_ROOT', () => {
  it('equals the message factory root', () => {
    expect([...MESSAGE_ROOT]).toEqual([...messageKeys.all]);
  });

  it('invalidateMessages invalidates that root only', () => {
    const invalidateQueries = vi.fn().mockResolvedValue(undefined);
    invalidateMessages({ invalidateQueries } as unknown as QueryClient);
    expect(invalidateQueries.mock.calls.map(([arg]) => arg.queryKey)).toEqual([['message']]);
  });
});
