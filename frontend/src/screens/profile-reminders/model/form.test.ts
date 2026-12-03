import { describe, expect, it } from 'vitest';

import { scheduledMoment, timingError, timingFields } from './form';

// FE16B-10: a one-time reminder used to be saved with no date at all (no scheduled_at), so nothing could fire it.
describe('reminder form timing', () => {
  const now = new Date(2026, 8, 23, 10, 0);
  const tomorrow = new Date(2026, 8, 24);

  it('requires a day for a one-time reminder', () => {
    expect(timingError({ recurrence: 'none', date: null, time: '08:00' }, now)).toBe('dateRequired');
    expect(timingFields({ recurrence: 'none', date: null, time: '08:00' })).toEqual({});
  });

  it('refuses a one-time moment that has passed', () => {
    expect(timingError({ recurrence: 'none', date: new Date(2026, 8, 23), time: '09:00' }, now)).toBe('pastDate');
    expect(timingError({ recurrence: 'none', date: new Date(2026, 8, 23), time: '11:00' }, now)).toBeNull();
  });

  it('sends the picked day and time as scheduledAt', () => {
    const fields = timingFields({ recurrence: 'none', date: tomorrow, time: '18:30' });
    expect(fields.recurrenceTime).toBeUndefined();
    expect(fields.scheduledAt).toBe(new Date(2026, 8, 24, 18, 30).toISOString());
    expect(timingError({ recurrence: 'none', date: tomorrow, time: '18:30' }, now)).toBeNull();
  });

  it('sends only the time of day for a repeating reminder', () => {
    expect(timingError({ recurrence: 'daily', date: null, time: '07:00' }, now)).toBeNull();
    expect(timingFields({ recurrence: 'weekly', date: tomorrow, time: '07:00' })).toEqual({ recurrenceTime: '07:00' });
  });

  it('needs a valid time', () => {
    expect(timingError({ recurrence: 'daily', date: null, time: '' }, now)).toBe('timeRequired');
    expect(scheduledMoment(tomorrow, '25:00')).toBeNull();
  });
});
