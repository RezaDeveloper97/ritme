import { describe, expect, it } from 'vitest';

import { THREAD_ERROR_BACKOFF, threadPollInterval } from './poll';

describe('threadPollInterval', () => {
  it('keeps the normal pace while pending or after a good read', () => {
    expect(threadPollInterval('success', 6000)).toBe(6000);
    expect(threadPollInterval('pending', 6000)).toBe(6000);
  });

  it('backs off after a failed read instead of stopping the poll', () => {
    const next = threadPollInterval('error', 6000);
    expect(next).not.toBe(false);
    expect(next).toBe(6000 * THREAD_ERROR_BACKOFF);
    expect(next).toBeGreaterThan(6000);
  });
});
