import { describe, expect, it } from 'vitest';

import { renewalDay } from './renewal';

describe('renewalDay', () => {
  it('takes the Tehran day of a UTC instant that is already the next day in Tehran', () => {
    // 2026-12-13 01:00 Tehran
    expect(renewalDay('2026-12-12T21:30:00Z')).toBe('2026-12-13');
  });

  it('keeps a Tehran-offset timestamp on its own day', () => {
    expect(renewalDay('2026-12-13T01:00:00+03:30')).toBe('2026-12-13');
    expect(renewalDay('2026-12-13T23:59:00+03:30')).toBe('2026-12-13');
  });

  it('keeps a UTC evening that is still the same Tehran day', () => {
    expect(renewalDay('2026-12-12T20:29:00Z')).toBe('2026-12-12');
  });

  it('passes a bare date through and refuses garbage', () => {
    expect(renewalDay('2026-12-13')).toBe('2026-12-13');
    expect(renewalDay('soon')).toBeNull();
    expect(renewalDay(null)).toBeNull();
  });
});
