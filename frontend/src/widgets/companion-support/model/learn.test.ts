import { describe, expect, it } from 'vitest';

import { dailyIndex, learnTopic } from './learn';

describe('learnTopic', () => {
  it('finds a topic by id', () => {
    expect(learnTopic('empathy').accent).toBe('warm');
  });
});

describe('dailyIndex', () => {
  it('turns over day by day and wraps', () => {
    const a = dailyIndex('2026-11-08', 5);
    expect(dailyIndex('2026-11-09', 5)).toBe((a + 1) % 5);
    expect(dailyIndex('2026-11-13', 5)).toBe(a);
  });

  it('is 0 for an empty list or a bad day', () => {
    expect(dailyIndex('2026-11-08', 0)).toBe(0);
    expect(dailyIndex('nope', 4)).toBe(0);
  });
});
