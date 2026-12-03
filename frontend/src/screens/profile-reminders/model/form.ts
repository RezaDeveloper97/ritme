import type { ReminderRecurrence } from '@/entities/reminder';

/**
 * The «یادآور تازه» form's timing (FE16B-10): a one-time reminder (recurrence `none`) needs a date and a time, sent as
 * `scheduledAt`; a repeating one needs only its time of day (`recurrenceTime`). Without this a one-time reminder was
 * saved with no date at all and could never fire.
 */
export interface ReminderTiming {
  recurrence: ReminderRecurrence;
  /** The picked day (start of day, local), or null. */
  date: Date | null;
  /** "HH:MM". */
  time: string;
}

/** Why the timing cannot be saved yet, or null when it can. */
export type TimingError = 'dateRequired' | 'timeRequired' | 'pastDate' | null;

const HHMM = /^([01]\d|2[0-3]):([0-5]\d)$/;

/** The picked day at the picked time, on the device clock; null when either is missing or malformed. */
export function scheduledMoment(date: Date | null, time: string): Date | null {
  const m = HHMM.exec(time);
  if (!date || !m) return null;
  const at = new Date(date);
  at.setHours(Number(m[1]), Number(m[2]), 0, 0);
  return at;
}

/** Validates the timing against now. */
export function timingError({ recurrence, date, time }: ReminderTiming, now: Date): TimingError {
  if (!HHMM.test(time)) return 'timeRequired';
  if (recurrence !== 'none') return null;
  const at = scheduledMoment(date, time);
  if (!at) return 'dateRequired';
  return at.getTime() <= now.getTime() ? 'pastDate' : null;
}

/** The create body's timing fields: `scheduledAt` (ISO instant) for a one-time reminder, else `recurrenceTime`. */
export function timingFields({ recurrence, date, time }: ReminderTiming): {
  scheduledAt?: string;
  recurrenceTime?: string;
} {
  if (recurrence === 'none') {
    const at = scheduledMoment(date, time);
    return at ? { scheduledAt: at.toISOString() } : {};
  }
  return HHMM.test(time) ? { recurrenceTime: time } : {};
}
