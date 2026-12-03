/**
 * Pure derivations for the pregnancy timeline, with no I/O — unit-tested in
 * `progress.test.ts` per the frontend definition of done.
 */

export type Trimester = 1 | 2 | 3;

/** Standard obstetric trimester boundaries: T1 ≤12w, T2 13–27w, T3 ≥28w. */
export function trimesterOfWeek(week: number): Trimester {
  if (week <= 12) return 1;
  if (week <= 27) return 2;
  return 3;
}
