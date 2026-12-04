import { addDays, fromApiDate, toApiDate } from '@/shared/lib/date';

import type { LoggedPeriod, PeriodSegment } from '../api/mutations';

/** The create / update / delete calls that turn `existing` into the editor's `segments`. */
export interface ReconcilePlan {
  deletes: number[];
  updates: { id: number; start: string; end: string | null }[];
  creates: { start: string; end: string | null }[];
}

/**
 * Diff the editor's contiguous `segments` against the logged `existing` periods
 * (see `useReconcilePeriods` for the rules). A period is claimed by the first
 * segment that overlaps it; later segments only match periods nobody claimed
 * yet, so a split period keeps its first part and the rest is created, instead
 * of two updates on the same id where the last one wins.
 */
export function planPeriodReconcile(
  segments: PeriodSegment[],
  existing: LoggedPeriod[],
  periodDuration: number,
  todayIso: string,
): ReconcilePlan {
  // How far a logged period visibly reaches: its recorded end, or (while open)
  // the profile's usual bleed length — which may run past today. Mirrors the
  // editor, where those still-to-come days are selected and editable.
  const effEnd = (p: LoggedPeriod) =>
    p.period_end_date ??
    toApiDate(addDays(fromApiDate(p.period_start_date), Math.max(0, periodDuration - 1)));
  const overlaps = (seg: PeriodSegment, s: string, e: string) => seg.start <= e && s <= seg.end;
  // Nothing that hasn't happened yet is stored as fact (user rule, 2026-12-04). A run reaching today or beyond
  // is saved ongoing (no end date): today and the days before it are logged, the days still to come stay the
  // engine's prediction (dashed on the calendar) until they actually pass. A run that starts in the future is
  // not saved at all.
  const endForSegment = (seg: PeriodSegment) => (seg.end >= todayIso ? null : seg.end);

  const claimed = new Set<number>();
  const deletes: number[] = [];
  const updates: ReconcilePlan['updates'] = [];
  const creates: ReconcilePlan['creates'] = [];

  for (const seg of segments.filter((s) => s.start <= todayIso)) {
    const hits = existing.filter((p) => !claimed.has(p.id) && overlaps(seg, p.period_start_date, effEnd(p)));
    if (hits.length === 0) {
      creates.push({ start: seg.start, end: endForSegment(seg) });
      continue;
    }
    const [keep, ...rest] = hits;
    claimed.add(keep!.id);
    for (const r of rest) {
      claimed.add(r.id);
      deletes.push(r.id);
    }
    // Untouched (range unchanged) → leave the record alone, preserving an
    // open period's ongoing status. Otherwise move it onto the segment.
    const unchanged = keep!.period_start_date === seg.start && effEnd(keep!) === seg.end;
    if (!unchanged) {
      updates.push({ id: keep!.id, start: seg.start, end: endForSegment(seg) });
    }
  }
  for (const p of existing) if (!claimed.has(p.id)) deletes.push(p.id);

  return { deletes: [...new Set(deletes)], updates, creates };
}
