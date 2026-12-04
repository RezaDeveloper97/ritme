/*
 * «وزن مجاز بارداری» (`/pregnancy/weight-gain`, tool `weight_gain`, goose 00152): the healthy total weight gain by
 * pre-pregnancy BMI (Institute of Medicine 2009 guidelines, used by ACOG and Iran's maternal-care protocol) and the
 * range it implies at a given week. Pure and unit-tested (§7); informational, never a verdict on the user (§11).
 *
 * The weekly curve: up to 0.5–2 kg by the end of week 13, then a straight line to the total range at week 40.
 */

export type WeightBmiBand = 'underweight' | 'normal' | 'overweight' | 'obese';

export interface WeightGainGuide {
  band: WeightBmiBand;
  bmi: number;
  /** Total gain over the pregnancy, kg. */
  total: { min: number; max: number };
  /** Second and third trimester gain per week, kg (singleton guidance; null for twins). */
  weekly: { min: number; max: number } | null;
}

const SINGLETON: Record<WeightBmiBand, { total: [number, number]; weekly: [number, number] }> = {
  underweight: { total: [12.5, 18], weekly: [0.44, 0.58] },
  normal: { total: [11.5, 16], weekly: [0.35, 0.5] },
  overweight: { total: [7, 11.5], weekly: [0.23, 0.33] },
  obese: { total: [5, 9], weekly: [0.17, 0.27] },
};

/** Twins (provisional IOM guidance; none exists for underweight, so the normal band is used). */
const TWINS: Record<WeightBmiBand, [number, number]> = {
  underweight: [17, 25],
  normal: [17, 25],
  overweight: [14, 23],
  obese: [11, 19],
};

const FIRST_TRIMESTER = { week: 13, min: 0.5, max: 2 } as const;
export const TERM_WEEK = 40;

/** Accepted inputs (also the form bounds). */
export const WEIGHT_LIMITS = { heightCm: [120, 220], weightKg: [30, 250] } as const;

const round1 = (n: number) => Math.round(n * 10) / 10;

export function bmiOf(weightKg: number, heightCm: number): number {
  const m = heightCm / 100;
  return round1(weightKg / (m * m));
}

export function bmiBand(bmi: number): WeightBmiBand {
  if (bmi < 18.5) return 'underweight';
  if (bmi < 25) return 'normal';
  if (bmi < 30) return 'overweight';
  return 'obese';
}

/** The guide for a pre-pregnancy weight and height; null when an input is out of range. */
export function weightGainGuide(prePregnancyKg: number, heightCm: number, twins = false): WeightGainGuide | null {
  const [hMin, hMax] = WEIGHT_LIMITS.heightCm;
  const [wMin, wMax] = WEIGHT_LIMITS.weightKg;
  if (!(heightCm >= hMin && heightCm <= hMax && prePregnancyKg >= wMin && prePregnancyKg <= wMax)) return null;
  const bmi = bmiOf(prePregnancyKg, heightCm);
  const band = bmiBand(bmi);
  const total = twins ? TWINS[band] : SINGLETON[band].total;
  return {
    band,
    bmi,
    total: { min: total[0], max: total[1] },
    weekly: twins ? null : { min: SINGLETON[band].weekly[0], max: SINGLETON[band].weekly[1] },
  };
}

/** The healthy gain range (kg) at `week` (clamped to 0..40), on the curve described above. */
export function gainRangeAt(guide: WeightGainGuide, week: number): { min: number; max: number } {
  const w = Math.min(TERM_WEEK, Math.max(0, week));
  if (w <= FIRST_TRIMESTER.week) {
    const f = w / FIRST_TRIMESTER.week;
    return { min: round1(FIRST_TRIMESTER.min * f), max: round1(FIRST_TRIMESTER.max * f) };
  }
  const f = (w - FIRST_TRIMESTER.week) / (TERM_WEEK - FIRST_TRIMESTER.week);
  return {
    min: round1(FIRST_TRIMESTER.min + (guide.total.min - FIRST_TRIMESTER.min) * f),
    max: round1(FIRST_TRIMESTER.max + (guide.total.max - FIRST_TRIMESTER.max) * f),
  };
}

export type WeightGainStatus = 'below' | 'within' | 'above';

export interface WeightGainCheck {
  /** Current − pre-pregnancy weight, kg (may be negative early on). */
  gained: number;
  range: { min: number; max: number };
  status: WeightGainStatus;
}

/** Where the current weight sits at `week`. */
export function checkWeightGain(guide: WeightGainGuide, prePregnancyKg: number, currentKg: number, week: number): WeightGainCheck {
  const gained = round1(currentKg - prePregnancyKg);
  const range = gainRangeAt(guide, week);
  const status: WeightGainStatus = gained < range.min ? 'below' : gained > range.max ? 'above' : 'within';
  return { gained, range, status };
}
