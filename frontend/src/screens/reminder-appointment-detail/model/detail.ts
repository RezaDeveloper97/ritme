import type { Appointment, RemindBefore } from '@/entities/care-reminder';
import type { WeekdayKey } from '@/shared/lib/date';
import { type IcsEvent } from '@/shared/lib/ics';

/*
 * Pure view-state for the appointment detail (v13_AppointmentDetail) — no
 * React, no locale, so countdown, pregnancy week, maps link and the calendar
 * file are unit-tested on their own.
 */

const REMIND_BEFORE_MINUTES: Record<RemindBefore, number> = {
  '1h': 60,
  '3h': 180,
  '1d': 1440,
  '2d': 2880,
};

export interface ScheduledParts {
  /** `Y-m-d`. */
  date: string;
  /** `HH:MM`. */
  time: string;
}

/** Tehran wall-clock `Y-m-d H:i:s` → date + `HH:MM`; null when absent/garbled. */
export function splitScheduled(value: string | null): ScheduledParts | null {
  const m = /^(\d{4}-\d{2}-\d{2})[ T](\d{2}:\d{2})/.exec(value ?? '');
  return m ? { date: m[1]!, time: m[2]! } : null;
}

const DAY_KEYS: readonly WeekdayKey[] = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'];

/** The weekday of a `Y-m-d` date (calendar-independent), for the hero eyebrow. */
export function weekdayOf(date: string): WeekdayKey | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (!m) return null;
  return DAY_KEYS[new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]))).getUTCDay()] ?? null;
}

/** Whole calendar days from `today` to the appointment date (both `Y-m-d`). */
export function daysUntil(date: string, today: string): number {
  const a = Date.parse(`${date}T00:00:00Z`);
  const b = Date.parse(`${today}T00:00:00Z`);
  return Math.round((a - b) / 86_400_000);
}

/**
 * Gestational week on the appointment date, from today's gestational age
 * (`totalDays`, as the pregnancy entity reports it) shifted by the countdown.
 * Null when outside 1..42 or unknown.
 */
export function pregnancyWeekAt(totalDaysToday: number | null | undefined, daysAhead: number): number | null {
  if (totalDaysToday == null || !Number.isFinite(totalDaysToday)) return null;
  const week = Math.floor((totalDaysToday + daysAhead) / 7) + 1;
  return week >= 1 && week <= 42 ? week : null;
}

/** «مسیریابی» — a generic maps search for the place; null for none or a link. */
export function mapsHref(appt: Pick<Appointment, 'location'>): string | null {
  const place = appt.location?.trim();
  if (!place || /^https?:\/\//i.test(place)) return null;
  return `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(place)}`;
}

/** The `.ics` event for «افزودن به تقویم» (alarm = remind_before); null without a time. */
export function appointmentIcsEvent(
  appt: Appointment,
  summary: string,
  description: string | null,
): IcsEvent | null {
  if (!splitScheduled(appt.scheduledAt)) return null;
  return {
    uid: `appointment-${appt.id}@ritme.app`,
    title: summary,
    description,
    location: appt.location,
    start: appt.scheduledAt as string,
    durationMinutes: 60,
    alarmMinutesBefore: appt.isActive ? alarmMinutes(appt) : null,
  };
}

/** When the reminder fires (wall clock), for «۱ روز قبل · ۴ مهر ساعت ۱۰:۳۰». */
export function reminderMoment(when: ScheduledParts, before: RemindBefore): ScheduledParts {
  const [y, mo, d] = when.date.split('-').map(Number);
  const [h, mi] = when.time.split(':').map(Number);
  const t = new Date(Date.UTC(y!, mo! - 1, d!, h!, mi! - REMIND_BEFORE_MINUTES[before]));
  const pad = (n: number) => String(n).padStart(2, '0');
  return {
    date: `${t.getUTCFullYear()}-${pad(t.getUTCMonth() + 1)}-${pad(t.getUTCDate())}`,
    time: `${pad(t.getUTCHours())}:${pad(t.getUTCMinutes())}`,
  };
}

/** Minutes between two wall-clock moments (b − a). */
function minutesBetween(a: ScheduledParts, b: ScheduledParts): number {
  const at = (p: ScheduledParts) => {
    const [y, mo, d] = p.date.split('-').map(Number);
    const [h, mi] = p.time.split(':').map(Number);
    return Date.UTC(y!, mo! - 1, d!, h!, mi!) / 60000;
  };
  return at(b) - at(a);
}

/**
 * The reminder as it will really fire (BE10-7): the API's `remind_at` is the chosen lead, or a shorter one still ahead
 * when the chosen moment had already passed at save. `none` = booked too close for any reminder; null = no time.
 * Without `remind_at` (an older API) it is `scheduledAt − remindBefore`.
 */
export type EffectiveReminder = { before: RemindBefore; at: ScheduledParts } | 'none' | null;

export function effectiveReminder(appt: Pick<Appointment, 'scheduledAt' | 'remindBefore' | 'remindAt'>): EffectiveReminder {
  const when = splitScheduled(appt.scheduledAt);
  if (!when) return null;
  if (appt.remindAt === undefined) return { before: appt.remindBefore, at: reminderMoment(when, appt.remindBefore) };
  if (appt.remindAt === null) return 'none';
  const at = splitScheduled(appt.remindAt);
  if (!at) return { before: appt.remindBefore, at: reminderMoment(when, appt.remindBefore) };
  const lead = minutesBetween(at, when);
  const before = (Object.keys(REMIND_BEFORE_MINUTES) as RemindBefore[]).find((k) => REMIND_BEFORE_MINUTES[k] === lead);
  return { before: before ?? appt.remindBefore, at };
}

/** The calendar alarm follows the reminder that really fires; none when no reminder is ahead. */
function alarmMinutes(appt: Appointment): number | null {
  const r = effectiveReminder(appt);
  if (r === 'none') return null;
  return REMIND_BEFORE_MINUTES[r ? r.before : appt.remindBefore];
}
