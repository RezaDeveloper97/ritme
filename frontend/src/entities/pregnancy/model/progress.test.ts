import { describe, expect, it } from 'vitest';

import { trimesterOfWeek } from './progress';

describe('trimesterOfWeek', () => {
  it('maps weeks to the standard obstetric trimesters', () => {
    expect(trimesterOfWeek(1)).toBe(1);
    expect(trimesterOfWeek(12)).toBe(1);
    expect(trimesterOfWeek(13)).toBe(2);
    expect(trimesterOfWeek(27)).toBe(2);
    expect(trimesterOfWeek(28)).toBe(3);
    expect(trimesterOfWeek(40)).toBe(3);
  });
});
