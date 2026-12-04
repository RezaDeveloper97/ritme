import { addDays, diffInDays, fromApiDate, toApiDate } from '@/shared/lib/date';

import type { LoggedPeriod, PeriodSegment } from '../api/mutations';

/**
 * The edit-period grid's state: `selected` days are bleeding days the user
 * logged or tapped (solid); `suggested` days are the coming days of a period —
 * the prediction from the usual length, always after today (dashed). Days that
 * have passed are never dashed: a period filled in for the past is solid and
 * the user trims or extends it. Both sets are saved; the split only changes how
 * they look. `tapped` holds the start of every run this session's tap created,
 * so tapping that start again undoes the whole run. ISO `YYYY-MM-DD` strings.
 */
export interface PeriodSelection {
  selected: Set<string>;
  suggested: Set<string>;
  tapped?: Set<string>;
}

/**
 * How far a tap after a period still counts as "it ended here" (the gap is filled) rather than a new period:
 * no period runs longer than this, or than the user's own usual length.
 */
const END_TAP_REACH_DAYS = 10;

const next = (iso: string, n = 1) => toApiDate(addDays(fromApiDate(iso), n));

/** Every ISO day in the inclusive [start, end] range. */
export function isoRange(start: string, end: string): string[] {
  const out: string[] = [];
  const first = fromApiDate(start);
  const count = diffInDays(fromApiDate(end), first) + 1;
  for (let i = 0; i < count; i += 1) out.push(toApiDate(addDays(first, i)));
  return out;
}

/**
 * Opening state from the logged history. A closed period is solid; an open one
 * (only its start is stored) is solid up to today and suggested for the rest of
 * the usual length, which is exactly the "dashed days" of the design.
 */
export function seedSelection(history: readonly LoggedPeriod[], periodDuration: number, todayIso: string): PeriodSelection {
  const selected = new Set<string>();
  const suggested = new Set<string>();
  for (const p of history) {
    if (p.period_end_date) {
      // A recorded end in the future (older data) still shows its coming days as a prediction only.
      for (const d of isoRange(p.period_start_date, p.period_end_date)) (d <= todayIso ? selected : suggested).add(d);
      continue;
    }
    for (const d of isoRange(p.period_start_date, next(p.period_start_date, Math.max(0, periodDuration - 1)))) {
      if (d <= todayIso) selected.add(d);
      else suggested.add(d);
    }
  }
  return { selected, suggested };
}

/**
 * One tap on `iso` (user rules, 2026-12-04). Inside a period:
 * - its first day: if this session's tap started that period, the whole period goes (undo, dashed days
 *   included); otherwise only that day is cleared;
 * - its last day is cleared (one day shorter);
 * - any other day becomes the last day: the days after it in that period are cleared («it ended here»).
 * On an empty day:
 * - right next to a period, it is added (one day longer);
 * - a few days after a period, the gap is filled: the tap marks where it ended;
 * - otherwise it starts a period and the usual length is filled in after it, stopping at any day already in
 *   another period — solid up to today, dashed (prediction) after today.
 * Dashed days left without a solid day in front of them are dropped.
 */
export function toggleDay(prev: PeriodSelection, iso: string, periodDuration: number, todayIso: string): PeriodSelection {
  const selected = new Set(prev.selected);
  const suggested = new Set(prev.suggested);
  const tapped = new Set(prev.tapped ?? []);
  const has = (d: string) => selected.has(d) || suggested.has(d);
  const put = (d: string) => (d <= todayIso ? selected : suggested).add(d);
  const drop = (d: string) => {
    selected.delete(d);
    suggested.delete(d);
  };

  const runs = toSegments([...selected, ...suggested]);
  const run = runs.find((s) => s.start <= iso && iso <= s.end);

  if (run) {
    const days = isoRange(run.start, run.end);
    if (iso === run.start) {
      if (tapped.has(iso) || run.start === run.end) days.forEach(drop);
      else drop(iso);
    } else if (iso === run.end) {
      drop(iso);
    } else {
      for (const d of days) if (d > iso) drop(d);
    }
  } else {
    const earlier = runs.filter((s) => s.end < iso);
    const before = earlier[earlier.length - 1];
    const reach = Math.max(END_TAP_REACH_DAYS, periodDuration);
    if (has(next(iso, -1)) || has(next(iso))) {
      put(iso);
    } else if (before && diffInDays(fromApiDate(iso), fromApiDate(before.start)) + 1 <= reach) {
      for (const d of isoRange(next(before.end), iso)) put(d);
    } else {
      put(iso);
      let merged = false;
      for (let i = 1; i < periodDuration; i += 1) {
        const d = next(iso, i);
        if (has(d)) {
          merged = true;
          break;
        }
        put(d);
        if (has(next(d))) merged = true;
      }
      // A start that ran into another period is not "this tap's period": undoing it would take the other too.
      if (!merged) tapped.add(iso);
    }
  }

  reflowOngoing(prev, { selected, suggested }, periodDuration, todayIso);
  return tidy({ selected, suggested, tapped });
}

/** The run (of solid + dashed days) that contains `iso`, if any. */
function runAt(sel: PeriodSelection, iso: string): PeriodSegment | undefined {
  return toSegments([...sel.selected, ...sel.suggested]).find((s) => s.start <= iso && iso <= s.end);
}

/**
 * The ongoing period's dashed days are a prediction from its start: when a tap moves that start (today was
 * tapped, then two days earlier — «it began two days ago»), the prediction moves with it, so it again ends
 * `periodDuration` days after the new start (user rule, 2026-12-04). Only a period that is ongoing before and
 * after the tap (it reaches past today) is reflowed; an explicitly ended one keeps no dashed days.
 */
function reflowOngoing(prev: PeriodSelection, sel: PeriodSelection, periodDuration: number, todayIso: string): void {
  const tomorrow = next(todayIso);
  const before = runAt(prev, todayIso);
  if (!before || !prev.suggested.has(tomorrow)) return;
  const after = runAt(sel, todayIso);
  if (!after || !sel.suggested.has(tomorrow) || after.start === before.start) return;
  for (let d = tomorrow; sel.suggested.has(d); d = next(d)) sel.suggested.delete(d);
  const end = next(after.start, Math.max(0, periodDuration - 1));
  for (let d = tomorrow; d <= end; d = next(d)) {
    if (sel.selected.has(d) || sel.suggested.has(d)) break;
    sel.suggested.add(d);
  }
}

/** Drops dashed runs with no solid day (a prediction of nothing) and `tapped` marks that are no longer a start. */
function tidy(sel: Required<PeriodSelection>): PeriodSelection {
  for (const seg of toSegments([...sel.selected, ...sel.suggested])) {
    const days = isoRange(seg.start, seg.end);
    if (!days.some((d) => sel.selected.has(d))) days.forEach((d) => sel.suggested.delete(d));
  }
  const starts = runStarts([...sel.selected, ...sel.suggested]);
  for (const d of [...sel.tapped]) if (!starts.has(d)) sel.tapped.delete(d);
  return sel;
}

/**
 * «ثبت پریود» from Today (user request, 2026-12-01): the editor opens as if the user had already tapped `iso` —
 * today selected plus the rest of her usual length suggested — so she only confirms; tapping today again undoes
 * it. A day that is already part of a period (logged or suggested) is left as it is: a tap there would clear or
 * trim it.
 */
export function preselectDay(prev: PeriodSelection, iso: string, periodDuration: number, todayIso: string): PeriodSelection {
  if (prev.selected.has(iso) || prev.suggested.has(iso)) return prev;
  return toggleDay(prev, iso, periodDuration, todayIso);
}

/** Contiguous runs of the given days, chronological. */
export function toSegments(days: Iterable<string>): PeriodSegment[] {
  const segments: PeriodSegment[] = [];
  for (const iso of [...days].sort()) {
    const last = segments[segments.length - 1];
    if (last && next(last.end) === iso) last.end = iso;
    else segments.push({ start: iso, end: iso });
  }
  return segments;
}

/** First day of every run (for the check badge). */
export function runStarts(days: Iterable<string>): Set<string> {
  return new Set(toSegments(days).map((s) => s.start));
}

/**
 * The run the start / end tiles describe: the one containing today, else the
 * latest run that has started, else the earliest upcoming one. Null when empty.
 */
export function focusRun(days: Iterable<string>, todayIso: string): PeriodSegment | null {
  const segments = toSegments(days);
  const current = segments.find((s) => s.start <= todayIso && s.end >= todayIso);
  if (current) return current;
  const started = segments.filter((s) => s.start <= todayIso);
  return started[started.length - 1] ?? segments[0] ?? null;
}
