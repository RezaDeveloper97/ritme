/*
 * The PMS / PMDD screening test (`/programs/pmdd/screen`, catalog `pms_screen_items`, goose 00147). A one-off,
 * retrospective screen in the spirit of the Premenstrual Symptoms Screening Tool: each item is rated
 * none · mild · moderate · severe for "the week before your period, in recent months". It is a door into the daily
 * PMDD questionnaire (`/programs/pmdd`), never a diagnosis — answers stay on the device and are not sent anywhere (§11).
 *
 * Items carry a kind (admin data, meta.kind):
 *   core     the four mood items of the PMDD criteria (swings, irritability, low mood, anxiety)
 *   symptom  the other symptoms
 *   impact   how much the symptoms got in the way (daily tasks, relationships, social life)
 */

export const PMS_SCREEN_KINDS = ['core', 'symptom', 'impact'] as const;
export type PmsScreenKind = (typeof PMS_SCREEN_KINDS)[number];

export interface PmsScreenItem {
  code: string;
  title: string;
  kind: PmsScreenKind;
}

/** 0 none · 1 mild · 2 moderate · 3 severe. */
export const PMS_RATINGS = [0, 1, 2, 3] as const;
export type PmsRating = (typeof PMS_RATINGS)[number];

export const PMS_SCREEN_RESULTS = ['pmdd', 'pms', 'mild', 'none'] as const;
export type PmsScreenResult = (typeof PMS_SCREEN_RESULTS)[number];

/** The item whose «severe» answer always shows the crisis lines (catalog code; also shown for a PMDD result). */
export const PMS_SAFETY_ITEM = 'low_mood';

/** Thresholds (counts of moderate-or-severe symptom items, core + symptom). */
export const PMS_THRESHOLDS = { pmdd: 5, pms: 4 } as const;

export type PmsAnswers = Readonly<Record<string, PmsRating>>;

/**
 * The screening result:
 * - pmdd: a core item severe, at least five symptom items moderate or severe, and an impact item severe;
 * - pms (moderate to severe PMS): a core item moderate+, at least four symptom items moderate+, an impact item moderate+;
 * - mild: any symptom rated at all;
 * - none.
 * Unanswered items count as «none».
 */
export function pmsScreenResult(items: readonly PmsScreenItem[], answers: PmsAnswers): PmsScreenResult {
  const rate = (code: string): PmsRating => answers[code] ?? 0;
  const symptoms = items.filter((i) => i.kind !== 'impact');
  const core = items.filter((i) => i.kind === 'core');
  const impact = items.filter((i) => i.kind === 'impact');
  const atLeast = (list: readonly PmsScreenItem[], r: PmsRating) => list.filter((i) => rate(i.code) >= r).length;

  if (atLeast(core, 3) >= 1 && atLeast(symptoms, 2) >= PMS_THRESHOLDS.pmdd && atLeast(impact, 3) >= 1) return 'pmdd';
  if (atLeast(core, 2) >= 1 && atLeast(symptoms, 2) >= PMS_THRESHOLDS.pms && atLeast(impact, 2) >= 1) return 'pms';
  if (atLeast(symptoms, 1) >= 1) return 'mild';
  return 'none';
}

/** Whether the result screen shows the crisis lines. */
export function pmsNeedsSupport(result: PmsScreenResult, answers: PmsAnswers): boolean {
  return result === 'pmdd' || (answers[PMS_SAFETY_ITEM] ?? 0) >= 2;
}
