import {
  BBT_RANGES,
  type BbtCycle,
  type BbtPoint,
  type BbtRange,
} from "@/entities/fertility";
import type { Reminder } from "@/entities/reminder";

/** Fewer current-cycle readings than this → empty state instead of a chart. */
export const MIN_READINGS = 3;
/** «یادآوری ثبت دمای فردا» fires daily at this local time. */
export const REMINDER_TIME = "07:00";

/** `?range=` → a supported range; anything else is the current cycle. */
export function parseRange(raw: string | undefined): BbtRange {
  const n = Number(raw);
  return (BBT_RANGES as readonly number[]).includes(n) ? (n as BbtRange) : 1;
}

/** «امروز صبح» — the current cycle's last point, only if it was logged today. */
export function todayReading(
  cycle: BbtCycle | undefined,
  today: string,
): BbtPoint | null {
  if (!cycle || cycle.points.length === 0) return null;
  const last = cycle.points.reduce((a, b) => (b.cycleDay > a.cycleDay ? b : a));
  return last.date === today ? last : null;
}

export function hasEnoughReadings(cycle: BbtCycle | undefined): boolean {
  return (cycle?.points.length ?? 0) >= MIN_READINGS;
}

/** The stable key (`meta.source`) of the daily BBT reminder this screen manages (FE15B-5). */
export const BBT_REMINDER_SOURCE = "fertility.bbt" as const;

/**
 * The active daily BBT reminder this screen created earlier, matched by its stable key — never by the translated
 * title, so a language switch (or an edited translation) neither hides it nor creates a second one. A reminder
 * created before the key existed (no source) is still found by the old rule: daily 07:00 with the current title.
 */
export function findBbtReminder(
  reminders: readonly Reminder[] | undefined,
  legacyTitle: string,
): Reminder | null {
  const active = reminders?.filter((r) => r.type === "custom" && r.isActive) ?? [];
  return (
    active.find((r) => r.source === BBT_REMINDER_SOURCE) ??
    active.find(
      (r) =>
        r.source === null &&
        r.recurrence === "daily" &&
        r.recurrenceTime === REMINDER_TIME &&
        r.title === legacyTitle,
    ) ??
    null
  );
}

/**
 * A-11: the chart itself is free, the coverline and the shift confirmation are
 * Plus. A locked user gets the readings and the fertile window without them
 * (the engine output is complete; this only trims what the UI draws).
 */
export function trimPlusDetail(cycles: BbtCycle[], locked: boolean): BbtCycle[] {
  return locked ? cycles.map((c) => ({ ...c, coverline: null, shiftDay: null })) : cycles;
}
