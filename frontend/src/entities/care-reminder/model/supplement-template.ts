import { DAY_EVERY_MAX, type DoseUnit, type Meal } from './types';

/*
 * «مکمل‌های من» (tool `supplements` of «خدمات» → «ابزارها», goose 00147): ready-made medication reminders per life
 * mode — catalog `supplement_templates`, audiences = the modes that see a template. Picking one opens the medication
 * form prefilled (`/reminders/medication/new?template=<code>`); the user still reviews and saves it. Content only —
 * nothing about the user is read or sent.
 */

export const SUPPLEMENT_TEMPLATE_GROUP = 'supplement_templates';

export interface SupplementTemplate {
  code: string;
  title: string;
  /** Why and when it's usually taken, plus «check with your doctor». */
  why: string | null;
  /** Tip saved into the reminder's notes («با آب‌پرتقال، نه با چای»). */
  note: string | null;
  unit: DoseUnit;
  amount: number;
  /** `HH:MM`. */
  time: string;
  meal: Meal | null;
  /** Every N days (1..DAY_EVERY_MAX). */
  everyDays: number;
}

/** The medication form's starting values for a template (title, one dose block, frequency, notes). */
export interface SupplementPrefill {
  title: string;
  dose: { time: string; amount: number; unit: DoseUnit; meal: Meal | null };
  everyDays: number;
  notes: string;
}

export function supplementPrefill(t: SupplementTemplate): SupplementPrefill {
  return {
    title: t.title,
    dose: { time: t.time, amount: t.amount, unit: t.unit, meal: t.meal },
    everyDays: Math.min(DAY_EVERY_MAX, Math.max(1, Math.round(t.everyDays))),
    notes: t.note ?? '',
  };
}
